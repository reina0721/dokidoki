import path from 'node:path';
import { fileURLToPath } from 'node:url';

process.exitCode = 0;
let emitted = false;

function emit(obj) {
  if (emitted) return;
  emitted = true;
  process.exitCode = 0;
  try {
    process.stdout.write(JSON.stringify(obj));
  } catch {
    process.stdout.write(
      '{"decision":"deny","reason":"PreToolUse guardrail failed to serialize hook output; denying fail-open execution."}'
    );
  }
}

function denyFailSafe(detail) {
  emit({
    decision: 'deny',
    reason: `PreToolUse guardrail caught ${detail}; refusing fail-open execution.`,
  });
}

process.on('uncaughtException', () => denyFailSafe('an uncaught internal exception'));
process.on('unhandledRejection', () => denyFailSafe('an unhandled promise rejection'));

const SCRIPT_DIR = path.dirname(fileURLToPath(import.meta.url));
const DEFAULT_REPO_ROOT = path.resolve(SCRIPT_DIR, '../..');

const BLOCKED_FRONTEND_BINS = new Set(['pnpm', 'pnpx', 'npm', 'yarn', 'npx', 'vite']);
const BLOCKED_MAKE_BINS = new Set(['make', 'gmake', 'mingw32-make', 'nmake']);
const BLOCKED_GO_SUBCOMMANDS = new Set([
  'build',
  'test',
  'run',
  'vet',
  'generate',
  'install',
  'mod',
  'work',
  'tool',
  'get',
  'clean',
  'fix',
]);
const CONTAINER_OR_LINUX_LAUNCHERS = new Set(['wsl', 'docker', 'docker-compose', 'podman']);

async function readStdin() {
  if (process.stdin.isTTY) return '';
  const chunks = [];
  for await (const chunk of process.stdin) {
    chunks.push(typeof chunk === 'string' ? Buffer.from(chunk) : chunk);
  }
  return Buffer.concat(chunks).toString('utf8');
}

function toWslPath(winOrPosixPath) {
  const raw = typeof winOrPosixPath === 'string' && winOrPosixPath.trim()
    ? winOrPosixPath.trim()
    : DEFAULT_REPO_ROOT;
  const normalized = raw.replaceAll('\\', '/');
  const driveMatch = /^([a-zA-Z]):(?:\/(.*))?$/.exec(normalized);
  if (driveMatch) {
    const drive = driveMatch[1].toLowerCase();
    const rest = (driveMatch[2] ?? '').replace(/\/+$/, '');
    return rest ? `/mnt/${drive}/${rest}` : `/mnt/${drive}`;
  }
  return normalized;
}

function normalizeExeBase(token) {
  if (!token) return '';
  const unquoted = stripOuterQuotes(token);
  const base = path.win32.basename(unquoted).toLowerCase();
  return base.replace(/\.(?:exe|cmd|bat|ps1|com)$/i, '');
}

function stripOuterQuotes(s) {
  if (s.length >= 2) {
    if ((s.startsWith('"') && s.endsWith('"')) || (s.startsWith("'") && s.endsWith("'"))) {
      return s.slice(1, -1);
    }
  }
  return s;
}

/**
 * Splits a shell command line into top-level statement token arrays,
 * respecting single/double quotes, escapes, and PowerShell here-strings.
 */
function splitStatementsAndTokens(commandLine) {
  const statements = [];
  let currentTokens = [];
  let buf = '';
  let quote = null; // "'" | '"' | null
  let i = 0;
  const n = commandLine.length;

  const pushToken = () => {
    if (buf.length > 0) {
      currentTokens.push(buf);
      buf = '';
    }
  };
  const pushStatement = () => {
    pushToken();
    if (currentTokens.length > 0) {
      statements.push(currentTokens);
      currentTokens = [];
    }
  };

  while (i < n) {
    const ch = commandLine[i];

    // PowerShell here-string: @' ... '@ or @" ... "@
    if (
      !quote &&
      ch === '@' &&
      (commandLine[i + 1] === "'" || commandLine[i + 1] === '"') &&
      (commandLine[i + 2] === '\n' || (commandLine[i + 2] === '\r' && commandLine[i + 3] === '\n'))
    ) {
      const q = commandLine[i + 1];
      const closeRe = q === "'" ? /\r?\n'@/g : /\r?\n"@/g;
      closeRe.lastIndex = i + 2;
      const m = closeRe.exec(commandLine);
      if (m) {
        buf += commandLine.slice(i, m.index + m[0].length);
        i = m.index + m[0].length;
        continue;
      }
    }

    if (quote === "'") {
      buf += ch;
      if (ch === "'" && commandLine[i + 1] === "'") {
        buf += "'";
        i += 2;
        continue;
      }
      if (ch === "'") quote = null;
      i++;
      continue;
    }

    if (quote === '"') {
      buf += ch;
      if ((ch === '`' || ch === '\\') && i + 1 < n) {
        buf += commandLine[i + 1];
        i += 2;
        continue;
      }
      if (ch === '"') quote = null;
      i++;
      continue;
    }

    // Outside quotes: line comments starting with #
    if (ch === '#' && (buf.length === 0 || /\s/.test(commandLine[i - 1] ?? ' '))) {
      pushToken();
      while (i < n && commandLine[i] !== '\n' && commandLine[i] !== '\r') i++;
      continue;
    }

    if (ch === "'" || ch === '"') {
      quote = ch;
      buf += ch;
      i++;
      continue;
    }

    // Escape outside quotes (PowerShell backtick)
    if (ch === '`' && i + 1 < n) {
      if (commandLine[i + 1] === '\n' || commandLine[i + 1] === '\r') {
        i += commandLine[i + 1] === '\r' && commandLine[i + 2] === '\n' ? 3 : 2;
        continue;
      }
      buf += commandLine[i + 1];
      i += 2;
      continue;
    }

    // Statement separators: ;, \r, \n, |, ||, &&, (, $(, @(
    if (ch === ';' || ch === '\n' || ch === '\r' || ch === '(' || ch === ')') {
      pushStatement();
      i++;
      continue;
    }
    if ((ch === '$' || ch === '@') && commandLine[i + 1] === '(') {
      pushStatement();
      i += 2;
      continue;
    }
    if (ch === '|') {
      pushStatement();
      i += commandLine[i + 1] === '|' ? 2 : 1;
      continue;
    }
    if (ch === '&') {
      if (commandLine[i + 1] === '&') {
        pushStatement();
        i += 2;
        continue;
      }
      // Redirection like 2>&1 or >&2
      if (commandLine[i - 1] === '>') {
        buf += ch;
        i++;
        continue;
      }
      // PowerShell call operator `& cmd` at start of statement
      if (buf.length === 0 && currentTokens.length === 0) {
        i++;
        continue;
      }
      pushStatement();
      i++;
      continue;
    }

    if (/\s/.test(ch)) {
      pushToken();
      i++;
      continue;
    }

    buf += ch;
    i++;
  }

  pushStatement();
  return statements;
}

function isEnvAssignment(token) {
  return /^\$env:[A-Za-z_][A-Za-z0-9_]*=/i.test(token) || /^[A-Za-z_][A-Za-z0-9_]*=/.test(token);
}

function isToolsGoPath(token) {
  const clean = stripOuterQuotes(token).replaceAll('\\', '/').replace(/^\.\//, '');
  return clean === 'tools/go' || clean === 'backend/tools/go' || clean.endsWith('/backend/tools/go');
}

function inspectGoInvocation(argsAfterGo) {
  let idx = 0;
  while (idx < argsAfterGo.length) {
    const tok = stripOuterQuotes(argsAfterGo[idx]);
    if (tok === '-C' && idx + 1 < argsAfterGo.length) {
      idx += 2;
      continue;
    }
    if (tok.startsWith('-C=')) {
      idx++;
      continue;
    }
    if (tok.startsWith('-')) {
      idx++;
      continue;
    }
    const sub = tok.toLowerCase();
    if (BLOCKED_GO_SUBCOMMANDS.has(sub)) {
      return `go ${sub}`;
    }
    return null;
  }
  return null;
}

function findHostToolchainViolation(commandLine, depth = 0) {
  if (depth > 4 || typeof commandLine !== 'string' || !commandLine.trim()) return null;

  const statements = splitStatementsAndTokens(commandLine);
  for (const rawTokens of statements) {
    let idx = 0;
    while (
      idx < rawTokens.length &&
      (rawTokens[idx] === '&' || rawTokens[idx] === '.' || isEnvAssignment(rawTokens[idx]))
    ) {
      idx++;
    }
    if (idx >= rawTokens.length) continue;

    const headRaw = rawTokens[idx];
    const headClean = stripOuterQuotes(headRaw);
    const headBase = normalizeExeBase(headRaw);
    const rest = rawTokens.slice(idx + 1);

    // Commands wrapped in wsl / docker / podman execute inside Linux container/VM.
    if (CONTAINER_OR_LINUX_LAUNCHERS.has(headBase)) {
      continue;
    }

    // Direct ./tools/go or sh/bash ./tools/go on Windows host without wsl/docker.
    if (isToolsGoPath(headClean)) {
      return { label: headClean, statement: rawTokens.join(' ') };
    }
    if ((headBase === 'sh' || headBase === 'bash') && rest.some(isToolsGoPath)) {
      return { label: `${headBase} ./tools/go`, statement: rawTokens.join(' ') };
    }

    // Frontend package managers & vite bundler on Windows host.
    if (BLOCKED_FRONTEND_BINS.has(headBase)) {
      return { label: headBase, statement: rawTokens.join(' ') };
    }

    // corepack pnpm / npm / yarn / npx
    if (headBase === 'corepack' && rest.length > 0) {
      const delegated = normalizeExeBase(rest[0]);
      if (BLOCKED_FRONTEND_BINS.has(delegated)) {
        return { label: `corepack ${delegated}`, statement: rawTokens.join(' ') };
      }
    }

    // Host make
    if (BLOCKED_MAKE_BINS.has(headBase)) {
      return { label: headBase, statement: rawTokens.join(' ') };
    }

    // Host go build / go test / go run / ...
    if (headBase === 'go') {
      const goHit = inspectGoInvocation(rest);
      if (goHit) {
        return { label: goHit, statement: rawTokens.join(' ') };
      }
    }

    // Nested Windows shell wrappers: cmd /c "...", powershell -Command "...", pwsh -c "..."
    if (headBase === 'cmd') {
      const cIdx = rest.findIndex(t => /^\/[ck]$/i.test(stripOuterQuotes(t)));
      if (cIdx !== -1 && cIdx + 1 < rest.length) {
        const inner = rest
          .slice(cIdx + 1)
          .map(stripOuterQuotes)
          .join(' ');
        const nestedHit = findHostToolchainViolation(inner, depth + 1);
        if (nestedHit) return nestedHit;
      }
    }

    if (headBase === 'powershell' || headBase === 'pwsh') {
      const cIdx = rest.findIndex(t => /^-(?:c|command)$/i.test(stripOuterQuotes(t)));
      if (cIdx !== -1 && cIdx + 1 < rest.length) {
        const inner = rest
          .slice(cIdx + 1)
          .map(stripOuterQuotes)
          .join(' ');
        const nestedHit = findHostToolchainViolation(inner, depth + 1);
        if (nestedHit) return nestedHit;
      }
    }

    if (headBase === 'start-process' || headBase === 'saps') {
      let targetTok = null;
      for (let j = 0; j < rest.length; j++) {
        const flag = stripOuterQuotes(rest[j]).toLowerCase();
        if ((flag === '-filepath' || flag === '-f') && j + 1 < rest.length) {
          targetTok = rest[j + 1];
          break;
        }
        if (!flag.startsWith('-') && !targetTok) {
          targetTok = rest[j];
        }
      }
      if (targetTok) {
        const nestedHit = findHostToolchainViolation(
          [targetTok, ...rest.filter(t => t !== targetTok)].map(stripOuterQuotes).join(' '),
          depth + 1
        );
        if (nestedHit) return nestedHit;
      }
    }

    if ((headBase === 'invoke-expression' || headBase === 'iex') && rest.length > 0) {
      const inner = rest.map(stripOuterQuotes).join(' ');
      const nestedHit = findHostToolchainViolation(inner, depth + 1);
      if (nestedHit) return nestedHit;
    }
  }

  return null;
}

function buildWslSuggestion(violationStatement, cwd) {
  const wslCwd = toWslPath(cwd);
  const trimmedStmt = violationStatement.trim().replaceAll('"', '\\"');
  return `wsl -- bash -lc "cd '${wslCwd}' && ${trimmedStmt}"`;
}

async function main() {
  const raw = await readStdin();
  if (!raw.trim()) {
    denyFailSafe('an empty stdin payload');
    return;
  }

  let payload;
  try {
    payload = JSON.parse(raw);
  } catch {
    denyFailSafe('malformed JSON on stdin');
    return;
  }

  if (!payload || typeof payload !== 'object' || Array.isArray(payload)) {
    denyFailSafe('a non-object stdin payload');
    return;
  }

  const forcedPlatform = process.env.DOKIDOKI_HOOK_PLATFORM;
  const isWindowsHost = forcedPlatform
    ? forcedPlatform === 'win32'
    : process.platform === 'win32' &&
      !process.env.WSL_DISTRO_NAME &&
      !process.env.WSL_INTEROP &&
      !(typeof payload.cwd === 'string' && payload.cwd.startsWith('/'));

  if (!isWindowsHost) {
    emit({});
    return;
  }

  const toolCall = payload.toolCall;
  if (!toolCall || typeof toolCall !== 'object' || Array.isArray(toolCall)) {
    denyFailSafe('a missing or invalid toolCall descriptor');
    return;
  }

  const toolName = typeof toolCall.name === 'string' ? toolCall.name : '';
  if (toolName && toolName !== 'run_command') {
    emit({});
    return;
  }

  const args = toolCall.args;
  const cmdLine = args?.CommandLine ?? args?.commandLine ?? args?.command;
  if (typeof cmdLine !== 'string') {
    denyFailSafe('a missing string CommandLine argument on run_command');
    return;
  }

  const violation = findHostToolchainViolation(cmdLine);
  if (!violation) {
    emit({});
    return;
  }

  const cwd =
    (typeof payload.cwd === 'string' && payload.cwd.trim()) ||
    (Array.isArray(payload.workspacePaths) && payload.workspacePaths[0]) ||
    DEFAULT_REPO_ROOT;
  const example = buildWslSuggestion(violation.statement, cwd);

  emit({
    decision: 'deny',
    reason:
      `Blocked direct Windows host execution of \`${violation.label}\`. ` +
      'DokiDoki runs all Node/Go package managers, bundlers, builds, and test suites inside Linux (WSL or Docker) ' +
      'to prevent cross-platform lockfile drift, native binary mismatches, and case-sensitivity bugs. ' +
      `Execute inside WSL instead, e.g.: ${example}`,
  });
}

try {
  await main();
} catch {
  denyFailSafe('an unexpected runtime error');
}
