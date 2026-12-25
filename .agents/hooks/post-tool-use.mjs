import fs from 'node:fs';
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
    process.stdout.write('{}');
  }
}

process.on('uncaughtException', () => emit({}));
process.on('unhandledRejection', () => emit({}));

const SCRIPT_DIR = path.dirname(fileURLToPath(import.meta.url));
const DEFAULT_REPO_ROOT = path.resolve(SCRIPT_DIR, '../..');

const SKILL_NAME_RE = /^[a-z0-9]+(?:-[a-z0-9]+)*$/;
const COPYLEFT_RE =
  /\b(?:SPDX-License-Identifier:\s*[^\r\n]*\bA?GPL\b|A?GPL(?:v?[123](?:\.\d+)?(?:-(?:only|or-later))?\+?)?|GNU\s+(?:Affero\s+)?General\s+Public\s+License)\b/i;
const PROHIBITION_CONTEXT_RE =
  /(?:禁止|严禁|不得|切勿|避免|拒绝|防范|勿混入|误混入|\b(?:forbid|forbidden|prohibit|prohibited|avoid|never\s+use|do\s+not\s+use|disallow)\b)/i;

async function readStdin() {
  if (process.stdin.isTTY) return '';
  const chunks = [];
  for await (const chunk of process.stdin) {
    chunks.push(typeof chunk === 'string' ? Buffer.from(chunk) : chunk);
  }
  return Buffer.concat(chunks).toString('utf8');
}

function toNativePath(rawPath) {
  if (typeof rawPath !== 'string' || !rawPath.trim()) return '';
  const trimmed = rawPath.trim();
  if (process.platform === 'win32') {
    const mnt = /^\/mnt\/([a-zA-Z])(?:\/(.*))?$/.exec(trimmed);
    if (mnt) {
      const rest = (mnt[2] ?? '').replaceAll('/', '\\');
      return `${mnt[1].toUpperCase()}:\\${rest}`;
    }
  } else {
    const winDrive = /^([a-zA-Z]):[\\/](.*)$/.exec(trimmed);
    if (winDrive) {
      const rest = winDrive[2].replaceAll('\\', '/');
      return `/mnt/${winDrive[1].toLowerCase()}/${rest}`;
    }
  }
  return trimmed;
}

function resolveTarget(rawPath, payload) {
  const nativeRaw = toNativePath(rawPath);
  if (!nativeRaw) return null;

  let baseRoot = DEFAULT_REPO_ROOT;
  const candidateRoots = [
    ...(Array.isArray(payload?.workspacePaths) ? payload.workspacePaths : []),
    payload?.cwd,
    DEFAULT_REPO_ROOT,
  ]
    .map(toNativePath)
    .filter(Boolean);

  for (const cand of candidateRoots) {
    try {
      if (fs.existsSync(path.join(cand, '.agents'))) {
        baseRoot = path.resolve(cand);
        break;
      }
    } catch {
      // Try next candidate.
    }
  }

  const absInitial = path.isAbsolute(nativeRaw)
    ? path.resolve(nativeRaw)
    : path.resolve(toNativePath(payload?.cwd) || baseRoot, nativeRaw);

  let relPosix = path.relative(baseRoot, absInitial).split(path.sep).join('/');
  if (relPosix === '..' || relPosix.startsWith('../') || path.isAbsolute(relPosix)) {
    return null;
  }

  // Support isolated worktrees under .agents/worktrees/<id>/...
  const wtMatch = /^\.agents\/worktrees\/([^/]+)\/(.+)$/.exec(relPosix);
  if (wtMatch) {
    const wtRoot = path.join(baseRoot, '.agents', 'worktrees', wtMatch[1]);
    return {
      repoRoot: wtRoot,
      absPath: absInitial,
      relPosix: wtMatch[2],
    };
  }

  return {
    repoRoot: baseRoot,
    absPath: absInitial,
    relPosix,
  };
}

function isGovernedAgentMarkdown(relPosix) {
  if (relPosix.startsWith('.agents/scratch/') || relPosix.startsWith('.agents/worktrees/')) {
    return false;
  }
  return (
    relPosix === 'AGENTS.md' ||
    /^[^/]+\/AGENTS\.md$/.test(relPosix) ||
    relPosix === '.agents/templates/AGENTS.md' ||
    /^\.agents\/skills\/.+\.md$/.test(relPosix)
  );
}

function validateYamlScalarSyntax(val, lineNo, key, issues) {
  if (!val) return '';
  if (val.startsWith('"')) {
    let closed = false;
    let out = '';
    for (let i = 1; i < val.length; i++) {
      if (val[i] === '\\' && i + 1 < val.length) {
        out += val[i + 1];
        i++;
        continue;
      }
      if (val[i] === '"') {
        const trailing = val.slice(i + 1).trim();
        if (trailing && !trailing.startsWith('#')) {
          issues.push({
            line: lineNo,
            code: 'yaml-trailing-tokens',
            message: `Unexpected trailing characters after quoted string in "${key}"`,
          });
        }
        closed = true;
        break;
      }
      out += val[i];
    }
    if (!closed) {
      issues.push({
        line: lineNo,
        code: 'yaml-unclosed-quote',
        message: `Unclosed double-quoted string for "${key}"`,
      });
    }
    return out;
  }

  if (val.startsWith("'")) {
    let closed = false;
    let out = '';
    for (let i = 1; i < val.length; i++) {
      if (val[i] === "'" && val[i + 1] === "'") {
        out += "'";
        i++;
        continue;
      }
      if (val[i] === "'") {
        const trailing = val.slice(i + 1).trim();
        if (trailing && !trailing.startsWith('#')) {
          issues.push({
            line: lineNo,
            code: 'yaml-trailing-tokens',
            message: `Unexpected trailing characters after single-quoted string in "${key}"`,
          });
        }
        closed = true;
        break;
      }
      out += val[i];
    }
    if (!closed) {
      issues.push({
        line: lineNo,
        code: 'yaml-unclosed-quote',
        message: `Unclosed single-quoted string for "${key}"`,
      });
    }
    return out;
  }

  if (val.startsWith('[') || val.startsWith('{')) {
    const open = val[0];
    const close = open === '[' ? ']' : '}';
    let depth = 0;
    let inQ = null;
    for (let i = 0; i < val.length; i++) {
      const c = val[i];
      if (inQ) {
        if (c === '\\' && inQ === '"') i++;
        else if (c === inQ) inQ = null;
        continue;
      }
      if (c === '"' || c === "'") inQ = c;
      else if (c === open) depth++;
      else if (c === close) depth--;
    }
    if (depth !== 0 || inQ) {
      issues.push({
        line: lineNo,
        code: 'yaml-unclosed-collection',
        message: `Unbalanced YAML flow collection for "${key}"`,
      });
    }
    return val;
  }

  // Strip inline YAML comment preceded by whitespace.
  const stripped = val.replace(/\s+#.*$/, '').trim();
  if (/:\s+\S/.test(stripped)) {
    issues.push({
      line: lineNo,
      code: 'yaml-unquoted-colon',
      message: `Unquoted nested ": " in "${key}" breaks strict YAML parsing; use ">-" block scalar or quotes`,
    });
  }
  return stripped;
}

function checkFrontmatter(relPosix, lines) {
  const issues = [];
  const skillMatch = /^\.agents\/skills\/([^/]+)\/SKILL\.md$/.exec(relPosix);
  const startsWithFence = lines[0]?.trim() === '---';

  if (!skillMatch && !startsWithFence) {
    return { issues, bodyStartLineIdx: 0 };
  }

  if (!startsWithFence) {
    issues.push({
      line: 1,
      code: 'frontmatter-missing',
      message: 'SKILL.md must begin with YAML frontmatter delimited by "---" on line 1',
    });
    return { issues, bodyStartLineIdx: 0 };
  }

  let closeIdx = -1;
  for (let i = 1; i < lines.length; i++) {
    if (lines[i].trim() === '---') {
      closeIdx = i;
      break;
    }
  }

  if (closeIdx === -1) {
    issues.push({
      line: 1,
      code: 'frontmatter-unclosed',
      message: 'YAML frontmatter starting at line 1 is missing its closing "---" delimiter',
    });
    return { issues, bodyStartLineIdx: lines.length };
  }

  const fields = new Map();
  let currentKey = null;
  let blockMode = false;

  for (let i = 1; i < closeIdx; i++) {
    const rawLine = lines[i];
    const lineNo = i + 1;

    if (/^\s*\t/.test(rawLine)) {
      issues.push({
        line: lineNo,
        code: 'yaml-tab-indent',
        message: 'YAML frontmatter forbids tab characters for indentation; use spaces',
      });
    }

    const trimmed = rawLine.trim();
    if (!trimmed || trimmed.startsWith('#')) continue;

    const isIndented = /^[ ]+/.test(rawLine);
    if (isIndented) {
      if (!currentKey) {
        issues.push({
          line: lineNo,
          code: 'yaml-orphan-indent',
          message: 'Unexpected indented YAML line without a parent key',
        });
        continue;
      }
      const entry = fields.get(currentKey);
      if (blockMode || entry.parts.length > 0 || trimmed.startsWith('-')) {
        entry.parts.push(trimmed);
      } else {
        entry.parts.push(trimmed);
      }
      continue;
    }

    blockMode = false;
    const kv = /^([A-Za-z0-9_-]+)\s*:(?:\s*(.*))?$/.exec(rawLine);
    if (!kv) {
      issues.push({
        line: lineNo,
        code: 'yaml-invalid-line',
        message: `Malformed YAML frontmatter line "${trimmed}"`,
      });
      currentKey = null;
      continue;
    }

    const key = kv[1];
    const rest = (kv[2] ?? '').trim();
    if (fields.has(key)) {
      issues.push({
        line: lineNo,
        code: 'yaml-duplicate-key',
        message: `Duplicate YAML frontmatter key "${key}"`,
      });
    }

    currentKey = key;
    if (/^[>|][+-]?(?:\s+#.*)?$/.test(rest)) {
      blockMode = true;
      fields.set(key, { line: lineNo, rawScalar: '', parts: [] });
    } else if (rest === '') {
      fields.set(key, { line: lineNo, rawScalar: '', parts: [] });
    } else {
      const parsedVal = validateYamlScalarSyntax(rest, lineNo, key, issues);
      fields.set(key, { line: lineNo, rawScalar: parsedVal, parts: parsedVal ? [parsedVal] : [] });
    }
  }

  if (skillMatch) {
    const expectedDir = skillMatch[1];
    const nameEntry = fields.get('name');
    const nameVal = nameEntry ? nameEntry.parts.join(' ').trim() : '';
    if (!nameVal) {
      issues.push({
        line: nameEntry?.line ?? 1,
        code: 'frontmatter-name-missing',
        message: 'SKILL.md frontmatter requires a non-empty "name" field',
      });
    } else if (!SKILL_NAME_RE.test(nameVal)) {
      issues.push({
        line: nameEntry.line,
        code: 'frontmatter-name-format',
        message: `Skill name "${nameVal}" must be lowercase kebab-case`,
      });
    } else if (nameVal !== expectedDir) {
      issues.push({
        line: nameEntry.line,
        code: 'skill-name-mismatch',
        message: `Skill frontmatter name "${nameVal}" does not match folder "${expectedDir}"`,
      });
    }

    const descEntry = fields.get('description');
    const descVal = descEntry ? descEntry.parts.join(' ').trim() : '';
    if (!descVal || descVal.length < 20) {
      issues.push({
        line: descEntry?.line ?? 1,
        code: 'frontmatter-description-short',
        message: 'SKILL.md frontmatter requires a "description" of at least 20 characters',
      });
    }

    const slashEntry = fields.get('disable-slash-command');
    if (slashEntry) {
      const slashVal = slashEntry.parts.join(' ').trim();
      if (slashVal !== 'true' && slashVal !== 'false') {
        issues.push({
          line: slashEntry.line,
          code: 'frontmatter-invalid-boolean',
          message: `"disable-slash-command" must be boolean true or false (got "${slashVal}")`,
        });
      }
    }
  }

  return { issues, bodyStartLineIdx: closeIdx + 1 };
}

function maskCodePreservingLines(lines, startIdx) {
  const masked = lines.map((line, idx) => (idx < startIdx ? '' : line));
  let fenceMarker = null;

  for (let i = startIdx; i < masked.length; i++) {
    const line = masked[i];
    const openMatch = /^ {0,3}(`{3,}|~{3,})/.exec(line);
    if (!fenceMarker) {
      if (openMatch) {
        fenceMarker = openMatch[1];
        masked[i] = '';
        continue;
      }
      // Mask inline code spans `...` on regular lines
      masked[i] = line.replace(/(`+)([\s\S]*?)\1/g, m => ' '.repeat(m.length));
    } else {
      if (
        openMatch &&
        openMatch[1][0] === fenceMarker[0] &&
        openMatch[1].length >= fenceMarker.length &&
        line.trim() === openMatch[1]
      ) {
        fenceMarker = null;
      }
      masked[i] = '';
    }
  }

  return masked;
}

function verifyExactPathOnDisk(repoRoot, targetAbs, dirCache) {
  const rel = path.relative(repoRoot, targetAbs);
  if (rel === '..' || rel.startsWith('..' + path.sep) || path.isAbsolute(rel)) {
    return 'outside-repository';
  }
  let cur = repoRoot;
  for (const part of rel.split(path.sep).filter(Boolean)) {
    if (!dirCache.has(cur)) {
      try {
        if (!fs.statSync(cur).isDirectory()) return 'missing-target';
        dirCache.set(cur, fs.readdirSync(cur));
      } catch {
        return 'missing-target';
      }
    }
    const entries = dirCache.get(cur);
    if (!entries.includes(part)) {
      return entries.some(e => e.toLowerCase() === part.toLowerCase())
        ? 'path-case-mismatch'
        : 'missing-target';
    }
    cur = path.join(cur, part);
  }
  return null;
}

function checkRelativeLinks(repoRoot, absFilePath, maskedLines) {
  const issues = [];
  const dirCache = new Map();
  const fileDir = path.dirname(absFilePath);

  const mdLinkRe =
    /!?\[(?:[^\[\]\\]|\\.|\[[^\]]*\])*\]\(\s*(?:<([^>\n]+)>|([^\s)\n]+))(?:\s+(?:"[^"]*"|'[^']*'|\([^)]*\)))?\s*\)/g;
  const htmlLinkRe = /<(?:a|img)\b[^>]*?\b(?:href|src)\s*=\s*(?:"([^"]+)"|'([^']+)'|([^\s>]+))/gi;

  for (let i = 0; i < maskedLines.length; i++) {
    const line = maskedLines[i];
    if (!line) continue;
    const lineNo = i + 1;
    const rawTargets = [];

    for (const m of line.matchAll(mdLinkRe)) {
      const target = m[1] ?? m[2];
      if (target) rawTargets.push(target);
    }
    for (const m of line.matchAll(htmlLinkRe)) {
      const target = m[1] ?? m[2] ?? m[3];
      if (target) rawTargets.push(target);
    }

    for (const target of rawTargets) {
      if (target.startsWith('#') || /^(?:[a-z][a-z0-9+.-]*:|\/\/)/i.test(target)) {
        continue;
      }
      const hashAt = target.indexOf('#');
      const queryAt = target.indexOf('?');
      const cut = [hashAt, queryAt, target.length].filter(v => v >= 0).reduce((a, b) => Math.min(a, b));

      let localPart;
      let fragmentPart;
      try {
        localPart = decodeURIComponent(target.slice(0, cut));
        fragmentPart = hashAt === -1 ? '' : decodeURIComponent(target.slice(hashAt + 1));
      } catch {
        issues.push({
          line: lineNo,
          code: 'invalid-link-encoding',
          message: `Malformed percent-encoding in link "${target}"`,
        });
        continue;
      }

      if (!localPart || /[<>{}$*]/.test(localPart)) continue;

      const resolved = localPart.startsWith('/')
        ? path.resolve(repoRoot, '.' + localPart)
        : path.resolve(fileDir, localPart);
      const relTarget = path.relative(repoRoot, resolved).split(path.sep).join('/');

      if (relTarget === '..' || relTarget.startsWith('../') || path.isAbsolute(relTarget)) {
        issues.push({
          line: lineNo,
          code: 'link-outside-repo',
          message: `Relative link "${target}" resolves outside the repository root`,
        });
        continue;
      }

      // Root AGENTS.md is checkout-local (.gitignore) and allowed when absent without fragment.
      if (relTarget === 'AGENTS.md' && !fs.existsSync(resolved) && !fragmentPart) {
        continue;
      }

      const status = verifyExactPathOnDisk(repoRoot, resolved, dirCache);
      if (status === 'missing-target') {
        issues.push({
          line: lineNo,
          code: 'broken-relative-link',
          message: `Broken relative link "${target}" (resolved "${relTarget}" does not exist)`,
        });
        continue;
      }
      if (status === 'path-case-mismatch') {
        issues.push({
          line: lineNo,
          code: 'link-case-mismatch',
          message: `Relative link "${target}" has filename case mismatch against "${relTarget}" (breaks on Linux)`,
        });
        continue;
      }

      if (fragmentPart && !/\.md$/i.test(resolved)) {
        const lineAnchor = /^L([1-9]\d*)(?:-L([1-9]\d*))?$/.exec(fragmentPart);
        if (lineAnchor) {
          try {
            const st = fs.statSync(resolved);
            if (st.isFile()) {
              const total = fs
                .readFileSync(resolved, 'utf8')
                .replace(/\r?\n$/, '')
                .split(/\r?\n/).length;
              const startL = Number(lineAnchor[1]);
              const endL = Number(lineAnchor[2] ?? lineAnchor[1]);
              if (startL > endL || endL > total) {
                issues.push({
                  line: lineNo,
                  code: 'invalid-source-line-anchor',
                  message: `Line anchor "#${fragmentPart}" out of range for "${relTarget}" (${total} lines)`,
                });
              }
            }
          } catch {
            // Ignore unreadable binary targets.
          }
        }
      }
    }
  }

  return issues;
}

function collectAddedFragments(toolCall) {
  const args = toolCall?.args;
  if (!args || typeof args !== 'object') return null;
  const fragments = [];
  if (typeof args.Content === 'string') fragments.push(args.Content);
  if (typeof args.Replacement === 'string') fragments.push(args.Replacement);
  if (Array.isArray(args.Edits)) {
    for (const edit of args.Edits) {
      if (edit && typeof edit.Replacement === 'string') {
        fragments.push(edit.Replacement);
      }
    }
  }
  return fragments.length > 0 ? fragments : null;
}

function checkCopyleftContamination(lines, toolCall) {
  const issues = [];
  const addedFragments = collectAddedFragments(toolCall);

  if (addedFragments) {
    const anyCopyleftInAdded = addedFragments.some(frag => COPYLEFT_RE.test(frag));
    if (!anyCopyleftInAdded) return issues;
  }

  const addedLinesSet = addedFragments
    ? new Set(
        addedFragments
          .flatMap(f => f.replaceAll('\r\n', '\n').split('\n'))
          .map(l => l.trim())
          .filter(Boolean)
      )
    : null;

  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];
    const m = COPYLEFT_RE.exec(line);
    if (!m) continue;
    if (addedLinesSet && !addedLinesSet.has(line.trim())) {
      const partialHit = [...addedLinesSet].some(fragLine => COPYLEFT_RE.test(fragLine) && line.includes(fragLine));
      if (!partialHit) continue;
    }
    const isSpdx = /SPDX-License-Identifier/i.test(line);
    if (!isSpdx && PROHIBITION_CONTEXT_RE.test(line)) {
      continue;
    }
    issues.push({
      line: i + 1,
      code: 'copyleft-license-contamination',
      message: `Detected copyleft GPL/AGPL license declaration ("${m[0]}") in governed agent markdown`,
    });
  }

  return issues;
}

async function main() {
  const raw = await readStdin();
  if (!raw.trim()) {
    emit({});
    return;
  }

  let payload;
  try {
    payload = JSON.parse(raw);
  } catch {
    emit({});
    return;
  }

  if (!payload || typeof payload !== 'object' || Array.isArray(payload)) {
    emit({});
    return;
  }

  if (typeof payload.error === 'string' && payload.error.trim().length > 0) {
    emit({});
    return;
  }

  const args = payload?.toolCall?.args;
  const rawPath = args?.Path ?? args?.TargetFile ?? args?.file_path ?? '';
  const target = resolveTarget(rawPath, payload);
  if (!target || !isGovernedAgentMarkdown(target.relPosix)) {
    emit({});
    return;
  }

  let content = null;
  if (fs.existsSync(target.absPath)) {
    try {
      content = fs.readFileSync(target.absPath, 'utf8');
    } catch {
      content = null;
    }
  } else if (typeof args?.Content === 'string') {
    content = args.Content;
  }

  if (typeof content !== 'string') {
    emit({});
    return;
  }

  const lines = content.replaceAll('\r\n', '\n').split('\n');
  const { issues: fmIssues, bodyStartLineIdx } = checkFrontmatter(target.relPosix, lines);
  const maskedLines = maskCodePreservingLines(lines, bodyStartLineIdx);
  const linkIssues = checkRelativeLinks(target.repoRoot, target.absPath, maskedLines);
  const licenseIssues = checkCopyleftContamination(lines, payload.toolCall);

  const allIssues = [...fmIssues, ...linkIssues, ...licenseIssues].sort((a, b) => a.line - b.line);
  if (allIssues.length === 0) {
    emit({});
    return;
  }

  const priorResult =
    typeof payload.result === 'string' && payload.result.trim().length > 0
      ? `${payload.result.trimEnd()}\n\n`
      : '';
  const details = allIssues
    .map(issue => `- ${target.relPosix}:${issue.line} [${issue.code}] ${issue.message}`)
    .join('\n');

  emit({
    overwriteResult: `${priorResult}[PostToolUse agent-doc-check] Found ${allIssues.length} issue(s) in ${target.relPosix}:\n${details}`,
  });
}

try {
  await main();
} catch {
  emit({});
}
