import fs from 'node:fs';
import path from 'node:path';
import { createHash } from 'node:crypto';
import { execFileSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { parsers } from './dependencies.mjs';
import { evidenceRevision, historicalDocument, openEvidence, preModernDocument, preModernRevision } from './archive.mjs';

const toolDir = path.dirname(fileURLToPath(import.meta.url));
const args = process.argv.slice(2);
const record = args[0] === '--record-reference-paths';
const fixture = args.length === 2 && args[0] === '--root';
if (args.length && !(record && args.length === 1) && !fixture) throw new Error('Unexpected doccheck argument');
const root = fs.realpathSync(fixture ? args[1] : path.resolve(toolDir, '../../..'));
const evidence = path.join(root, 'backend/.cache/architecture-evidence/ci');
const indexFile = path.join(toolDir, 'references.json');
const pins = JSON.parse(fs.readFileSync(indexFile, 'utf8'));
const discovered = new Map();
const checkoutPresent = new Set();
const git = (cwd, args) => execFileSync('git', args, {cwd, encoding: 'utf8', maxBuffer: 16*1024*1024}).trimEnd();
for (const [name, pin] of Object.entries(pins)) {
  const checkout = path.join(root, '.references', name);
  if (fs.existsSync(checkout)) {
    if (git(checkout, ['rev-parse', 'HEAD']) !== pin.commit) throw new Error('Reference revision mismatch: ' + name);
    checkoutPresent.add(name);
  } else if (record) throw new Error('Restore the pinned reference checkout: ' + name);
  discovered.set(name, {});
}
const {MarkdownIt, Slugger: GithubSlugger} = await parsers(toolDir, path.resolve(toolDir, '../..'));
const md = new MarkdownIt({ html: true });
const documents = new Map();
const posix = value => value.split(path.sep).join('/');
const display = filename => posix(path.relative(root, filename));
const textOf = tokens => tokens.map(token => {
  if (token.children) return textOf(token.children);
  if (token.type === 'text' || token.type === 'code_inline') return token.content;
  if (token.type === 'softbreak' || token.type === 'hardbreak') return ' ';
  return '';
}).join('');

function parseMarkdown(source) {
  const tokens = md.parse(source, {});
  const slugger = new GithubSlugger();
  const ids = new Set();
  const links = [];
  function addHtml(fragment, line) {
    for (const tag of fragment.matchAll(/<(?:a|img)\b[^>]*>/gi)) {
      for (const a of tag[0].matchAll(/\b(href|src|name|id)\s*=\s*(?:"([^"]+)"|'([^']+)'|([^\s>]+))/gi)) {
        const value = a[2] ?? a[3] ?? a[4];
        if (/^(name|id)$/i.test(a[1])) ids.add(value);
        else links.push({ target: value, line });
      }
    }
  }
  function visit(tokens, line) {
    for (const t of tokens) {
      if (t.type === 'link_open' || t.type === 'image') {
        const target = t.attrGet(t.type === 'image' ? 'src' : 'href');
        if (target) links.push({ target, line });
      }
      if (t.type === 'html_block' || t.type === 'html_inline') addHtml(t.content, line);
      if (t.children) visit(t.children, line);
    }
  }
  let blockLine = 1;
  for (let i = 0; i < tokens.length; i++) {
    const t = tokens[i];
    if (t.map) blockLine = t.map[0] + 1;
    if (t.type === 'heading_open') ids.add(slugger.slug(textOf(tokens[i + 1].children || [])));
    visit([t], blockLine);
  }
  return { source, ids, links };
}

function readMarkdown(filename, snapshot) {
  const key = snapshot ? snapshot.revision + ':' + filename : filename;
  if (!documents.has(key)) {
    const source = snapshot ? snapshot.read(display(filename)) : fs.readFileSync(filename, 'utf8');
    documents.set(key, parseMarkdown(source));
  }
  return documents.get(key);
}

const names = git(root, ['ls-files', '-z', '--cached', '--others', '--exclude-standard', '--', '*.md']).split('\0').filter(Boolean);
if (fs.existsSync(path.join(root, 'AGENTS.md'))) names.push('AGENTS.md');
const files = [...new Set(names)].sort().map(p => path.join(root,p)).filter(p => fs.existsSync(p));
const treeHash = createHash('sha256');
const issues = [];
const localCheckoutTargets = [];
const totals = { local: 0, withFragment: 0, checkoutOnly: 0, external: 0, markdownHeadings: 0 };
const rows = [];
const directoryEntries = new Map();
const checkoutTarget = f => f === 'AGENTS.md' || f.startsWith('.references/');
function fileStatus(filename) {
  let parent = root;
  for (const part of path.relative(root, filename).split(path.sep).filter(Boolean)) {
    if (!directoryEntries.has(parent)) {
      if (!fs.statSync(parent).isDirectory()) return 'missing-target';
      directoryEntries.set(parent, fs.readdirSync(parent));
    }
    const names = directoryEntries.get(parent);
    if (!names.includes(part)) {
      return names.some(n => n.toLowerCase() === part.toLowerCase()) ? 'path-case-mismatch' : 'missing-target';
    }
    parent = path.join(parent, part);
    if (fs.lstatSync(parent).isSymbolicLink()) {
      if (!fs.existsSync(parent)) return 'missing-target';
      const relative = path.relative(root, fs.realpathSync(parent));
      if (relative === '..' || relative.startsWith('..' + path.sep) || path.isAbsolute(relative)) return 'outside-repository';
    }
  }
  return null;
}
// Same-repository permalinks are evidence about a specific Git object, even
// when its old path has disappeared from the working tree.
const permalink = /^https:\/\/github\.com\/reina0721\/dokidoki\/(blob|tree)\/([a-f0-9]{40})(?:\/([^?#]*))?(?:#(.*))?$/;
const snapshots = new Map();
function permalinkIssue(match) {
  const [, kind, revision, rawPath = '', rawFragment = ''] = match;
  let name, fragment;
  try {
    name = decodeURIComponent(rawPath);
    fragment = decodeURIComponent(rawFragment);
  } catch { return 'invalid-percent-encoding'; }
  if (name && name.split('/').some(part => !part || part === '.' || part === '..' || part.includes('\\'))) return 'invalid-archive-path';
  if (!snapshots.has(revision)) {
    try { snapshots.set(revision, openEvidence(root, revision)); }
    catch { snapshots.set(revision, null); }
  }
  const tree = snapshots.get(revision);
  if (!tree) return 'missing-archive-revision';
  const missing = tree.status(name);
  if (missing) return missing;
  if (kind === 'tree' ? !tree.directory(name) : !tree.file(name)) return 'archive-object-kind';
  return fragmentIssue(path.join(root, name), fragment, tree);
}

function fragmentIssue(checked, fragment, snapshot) {
  if (!fragment) return null;
  const name = display(checked);
  const directory = snapshot ? snapshot.directory(name) : fs.statSync(checked).isDirectory();
  const markdown = directory ? path.join(checked, 'README.md') : checked;
  if (/\.md$/i.test(markdown) && (snapshot ? snapshot.file(display(markdown)) : fs.existsSync(markdown))) {
    return readMarkdown(markdown, snapshot).ids.has(fragment) ? null : 'missing-markdown-anchor';
  }
  const lines = /^L([1-9]\d*)(?:-L([1-9]\d*))?$/.exec(fragment);
  if (!lines || directory) return 'unverified-non-markdown-anchor';
  const source = snapshot ? snapshot.read(name) : fs.readFileSync(checked, 'utf8');
  const count = source.replace(/\r?\n$/, '').split(/\r?\n/).length;
  const start = Number(lines[1]), end = Number(lines[2] ?? lines[1]);
  return start > end || end > count ? 'invalid-source-line' : null;
}

const recordsRevision = '0769dc4ae2f60c260df05e68c0ef9a75cf0663f3';
const localRecordPrefix = 'backend/.cache/architecture-evidence/';
let evidenceTree, preModernTree, recordsTree;
for (const file of files) {
  const { source, links, ids } = readMarkdown(file);
  const from = display(file);
  if (historicalDocument(from)) evidenceTree ??= openEvidence(root);
  if (preModernDocument(from)) preModernTree ??= openEvidence(root, preModernRevision);
  const historical = historicalDocument(from) && evidenceTree.unchanged(from, source);
  const preModern = !historical && preModernDocument(from) && preModernTree.unchanged(from, source);
  treeHash.update(from).update('\0').update(source.replaceAll('\r\n', '\n')).update('\0');
  const row = { source: from, local: 0, withFragment: 0, checkoutOnly: 0, external: 0, markdownHeadings: ids.size };
  for (const { target, line } of links) {
    const archive = permalink.exec(target);
    if (archive) {
      row.local++;
      if (archive[4]) row.withFragment++;
      const reason = permalinkIssue(archive);
      if (reason) issues.push({from, line, to: target, reason});
      continue;
    }
    if (/^(?:[a-z][a-z0-9+.-]*:|\/\/)/i.test(target)) { row.external++; continue; }
    row.local++;
    const hashAt = target.indexOf('#');
    const queryAt = target.indexOf('?');
    const cut = [hashAt, queryAt, target.length].filter(v => v >= 0).reduce((a, b) => Math.min(a, b));
    let local, fragment;
    try {
      local = decodeURIComponent(target.slice(0, cut));
      fragment = hashAt === -1 ? '' : decodeURIComponent(target.slice(hashAt + 1));
    } catch { issues.push({ from, line, reason: 'invalid-percent-encoding' }); continue; }
    if (fragment) row.withFragment++;
    const filename = local === '' ? file : local.startsWith('/') ? path.resolve(root, '.' + local) : path.resolve(path.dirname(file), local);
    const to = display(filename);
    if (to === '..' || to.startsWith('../') || path.isAbsolute(to)) { issues.push({ from, line, reason: 'outside-repository' }); continue; }
    if (checkoutTarget(to)) {
      row.checkoutOnly++;
      localCheckoutTargets.push({ from, line, to });
    }
    if (to === 'AGENTS.md' || to === '.references/AGENTS.md') {
      if (!fs.existsSync(filename) && !fragment) continue;
    } else if (to.startsWith('.references/')) {
      const [, name, ...parts] = to.split('/');
      const pin = pins[name], key = parts.join('/');
      if (!pin || !key) { issues.push({from,line,to,reason:'unknown-reference'}); continue; }
      if (!checkoutPresent.has(name)) {
        if (!pin.targets[key] || fragment && !pin.targets[key].anchors.includes(fragment)) issues.push({from,line,to,fragment,reason:'reference-not-verified-at-pinned-revision'});
        continue;
      }
      const known = discovered.get(name);
      if (!known[key]) {
        try {
          const checkout = path.join(root, '.references', name);
          const object = git(checkout, ['rev-parse','--verify',pin.commit+':'+key]);
          known[key] = {object, anchors: []};
        } catch { issues.push({from,line,to,reason:'target-missing-from-pinned-git-tree'}); continue; }
      }
      if (fragment && !known[key].anchors.includes(fragment)) known[key].anchors.push(fragment);
      if (!record && (pin.targets[key]?.object !== known[key].object || fragment && !pin.targets[key].anchors.includes(fragment))) {
        issues.push({from,line,to,fragment,reason:'refresh-verified-reference-paths'});
      }
    }
    // Archive-to-archive links resolve in the pinned revision. The design index
    // still links its other topic pages in the current edition.
    const design = 'docs/architecture-upgrade/capability-semantics/';
    let snapshot = null;
    if (historical && !checkoutTarget(to) && !(from.startsWith(design) && to.startsWith(design))) {
      snapshot = evidenceTree;
    } else if (preModern && !checkoutTarget(to)) {
      snapshot = preModernTree;
    }
    let checked = filename;
    if (snapshot && to.startsWith(localRecordPrefix)) {
      // These historical reports linked locally generated records. Their preserved
      // copies identify the exact revision and scope of the independent reruns.
      checked = path.join(root, design, 'evidence', to.slice(localRecordPrefix.length));
      recordsTree ??= openEvidence(root, recordsRevision);
      snapshot = recordsTree;
    }
    const checkedPath = display(checked);
    const missing = snapshot ? snapshot.status(checkedPath) : fileStatus(checked);
    if (missing) { issues.push({ from, line, to, fragment, reason: missing }); continue; }
    const reason = fragmentIssue(checked, fragment, snapshot);
    if (reason) issues.push({from, line, to, fragment, reason});
  }
  rows.push(row);
  for (const k of Object.keys(totals)) totals[k] += row[k];
}
if (record && issues.length === 0) {
  for (const [name, pin] of Object.entries(pins)) {
    const found = discovered.get(name);
    for (const target of Object.values(found)) target.anchors.sort();
    pin.targets = Object.fromEntries(Object.keys(found).sort().map(key => [key,found[key]]));
  }
  fs.writeFileSync(indexFile, JSON.stringify(pins,null,2)+'\n');
}
fs.mkdirSync(evidence,{recursive:true});
const report = {
  schema: 1, gitHead: execFileSync('git', ['rev-parse', 'HEAD'], { cwd: root, encoding: 'utf8' }).trim(),
  scope: 'Git-tracked and non-ignored repository Markdown plus local AGENTS when present. Optional reference checkouts are read-only and verified against pinned revisions.',
  parser: 'markdown-it and github-slugger from the checked-in lockfile; exact path component case. External URLs are counted, not fetched.',
  scopeHash: 'SHA-256 over each sorted UTF-8 relative POSIX path, NUL, UTF-8 text normalized to LF, NUL.',
  evidenceRevision, recordsRevision, scopeSha256: treeHash.digest('hex'), documentCount: rows.length, totals, issues, localCheckoutTargets, rows
};
fs.writeFileSync(path.join(evidence, 'documentation-links.json'), JSON.stringify(report, null, 2) + '\n');
process.stdout.write(JSON.stringify({ documents: rows.length, ...totals, issues: issues.length, sha256: report.scopeSha256 }) + '\n');
if (issues.length) {
  for (const issue of issues) console.error(`${issue.from}:${issue.line} ${issue.reason} ${issue.to ?? ''} ${issue.fragment ?? ''}`);
  process.exitCode = 1;
}
