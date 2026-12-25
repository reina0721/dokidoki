import fs from 'node:fs';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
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

function isExistingDir(candidate) {
  if (typeof candidate !== 'string' || !candidate.trim()) return false;
  try {
    return fs.statSync(candidate).isDirectory();
  } catch {
    return false;
  }
}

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

function resolveWorkDir(payload) {
  const nativeCwd = toNativePath(payload?.cwd);
  if (isExistingDir(nativeCwd)) return path.resolve(nativeCwd);
  if (Array.isArray(payload?.workspacePaths)) {
    for (const p of payload.workspacePaths) {
      const nativeWs = toNativePath(p);
      if (isExistingDir(nativeWs)) return path.resolve(nativeWs);
    }
  }
  return DEFAULT_REPO_ROOT;
}

function resolveGitCommonDirFast(startDir) {
  let cur = path.resolve(startDir);
  while (true) {
    const dotGit = path.join(cur, '.git');
    try {
      const st = fs.statSync(dotGit);
      if (st.isDirectory()) return dotGit;
      if (st.isFile()) {
        const raw = fs.readFileSync(dotGit, 'utf8').trim();
        const match = /^gitdir:\s*(.+)$/i.exec(raw);
        if (match) {
          const gitDir = path.resolve(cur, match[1].trim());
          const commonDirFile = path.join(gitDir, 'commondir');
          if (fs.existsSync(commonDirFile)) {
            const relCommon = fs.readFileSync(commonDirFile, 'utf8').trim();
            const resolved = path.resolve(gitDir, relCommon);
            if (isExistingDir(resolved)) return resolved;
          }
          if (isExistingDir(gitDir)) return gitDir;
        }
      }
    } catch {
      // Continue walking upward.
    }
    const parent = path.dirname(cur);
    if (parent === cur) break;
    cur = parent;
  }
  try {
    const out = execFileSync('git', ['rev-parse', '--git-common-dir'], {
      cwd: startDir,
      encoding: 'utf8',
      timeout: 1200,
      windowsHide: true,
      stdio: ['ignore', 'pipe', 'ignore'],
    }).trim();
    if (out) {
      const resolved = path.resolve(startDir, out);
      if (isExistingDir(resolved)) return resolved;
    }
  } catch {
    // Fall through if not a git repository.
  }
  return null;
}

function readGitBranchSummary(workDir) {
  try {
    const out = execFileSync(
      'git',
      ['status', '--short', '--branch', '--untracked-files=normal'],
      {
        cwd: workDir,
        encoding: 'utf8',
        timeout: 1800,
        windowsHide: true,
        maxBuffer: 2 * 1024 * 1024,
        stdio: ['ignore', 'pipe', 'ignore'],
      }
    );
    const lines = out.replaceAll('\r\n', '\n').split('\n').filter(Boolean);
    let branch = 'HEAD';
    let modified = 0;
    let untracked = 0;
    for (const line of lines) {
      if (line.startsWith('## ')) {
        branch = line.slice(3).trim() || 'HEAD';
      } else if (line.startsWith('?? ')) {
        untracked++;
      } else {
        modified++;
      }
    }
    const state = modified === 0 && untracked === 0 ? 'clean' : `dirty:${modified}M/${untracked}U`;
    return `${branch} (${state})`;
  } catch {
    return null;
  }
}

function readActiveTaskSummary(gitCommonDir) {
  if (!gitCommonDir) return '';
  const tasksDir = path.join(gitCommonDir, 'agent-tasks');
  const boardPath = path.join(tasksDir, 'board.json');
  const lockPath = path.join(tasksDir, 'board.lock');
  const hasLock = fs.existsSync(lockPath);

  let active = [];
  if (fs.existsSync(boardPath)) {
    try {
      const parsed = JSON.parse(fs.readFileSync(boardPath, 'utf8'));
      if (Array.isArray(parsed?.tasks)) {
        active = parsed.tasks.filter(
          t => t && typeof t === 'object' && typeof t.status === 'string' && t.status !== 'completed'
        );
      }
    } catch {
      return hasLock ? ' | taskcoord: board=unreadable lock=held' : ' | taskcoord: board=unreadable';
    }
  }

  if (active.length === 0 && !hasLock) {
    return '';
  }

  const shown = active.slice(0, 4).map(t => {
    const id = typeof t.id === 'string' ? t.id : '?';
    const mode = typeof t.mode === 'string' ? t.mode : '?';
    const status = typeof t.status === 'string' ? t.status : '?';
    const scopes = Array.isArray(t.writeScopes) && t.writeScopes.length > 0
      ? ` write=${t.writeScopes.slice(0, 3).join(',')}${t.writeScopes.length > 3 ? ',...' : ''}`
      : '';
    return `${id}(${mode}/${status}${scopes})`;
  });
  const overflow = active.length > 4 ? ` +${active.length - 4} more` : '';
  const lockTag = hasLock ? ' [board.lock=held]' : '';
  if (shown.length === 0) {
    return ` | taskcoord:${lockTag}`;
  }
  return ` | taskcoord(${active.length}): ${shown.join('; ')}${overflow}${lockTag}`;
}

async function main() {
  const raw = await readStdin();
  let payload = {};
  if (raw.trim()) {
    const parsed = JSON.parse(raw);
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      emit({});
      return;
    }
    payload = parsed;
  }

  const workDir = resolveWorkDir(payload);
  const gitSummary = readGitBranchSummary(workDir);
  if (!gitSummary) {
    emit({});
    return;
  }

  const gitCommonDir = resolveGitCommonDirFast(workDir);
  const taskSummary = readActiveTaskSummary(gitCommonDir);
  const line = `[dokidoki-session] branch=${gitSummary}${taskSummary}`;

  emit({
    injectSteps: [
      {
        systemMessage: {
          systemMessage: line,
        },
      },
    ],
  });
}

try {
  await main();
} catch {
  emit({});
}
