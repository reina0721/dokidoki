import {execFileSync} from 'node:child_process';
import {createHash} from 'node:crypto';

export const evidenceRevision = 'e82dc0a549695549b03bd27789f343b90a937462';
export const preModernRevision = '45c76241f0177eda8b4f11188ed013069b571d7b';

export function historicalDocument(name) {
  const base = 'docs/architecture-upgrade/';
  return name.startsWith(base + 'foundation-review/') || name.startsWith(base + 'community-evolution/') ||
    name.startsWith(base + '01-current-state/') && name !== base + '01-current-state/routes-and-setups.md' ||
    name === base + '05-tech-stack/evaluation-matrix.md' || name === base + '06-migration-and-acceptance/phased-roadmap.md' ||
    name === 'docs/architecture-upgrade-plan.md' || name === 'docs/wheel-replace-plan.md';
}

export function preModernDocument(name) {
  const base = 'docs/architecture-upgrade/';
  return name === 'docs/distill-spec.md' ||
    name === base + '01-current-state/routes-and-setups.md' ||
    name.startsWith(base + '02-kernel-and-contexts/') ||
    name.startsWith(base + '03-extension-ecosystem/') ||
    name === base + '05-tech-stack/minimal-custom-scope.md';
}

// All lookups share the same Git tree. New and edited pages keep checking the working tree.
export function openEvidence(root, revision = evidenceRevision) {
  const git = args => execFileSync('git', args, {cwd: root, encoding: 'utf8', maxBuffer: 32 * 1024 * 1024});
  const entries = new Map();
  const folded = new Set();
  for (const row of git(['ls-tree', '-rz', '-t', '--full-tree', revision]).split('\0')) {
    if (!row) continue;
    const tab = row.indexOf('\t');
    const [mode, kind, object] = row.slice(0, tab).split(' ');
    const name = row.slice(tab + 1);
    entries.set(name, {mode, kind, object});
    folded.add(name.toLowerCase());
  }
  const blobs = new Map();
  return {
    revision,
    unchanged(name, source) {
      const canonical = source.replaceAll('\r\n', '\n');
      const header = 'blob ' + Buffer.byteLength(canonical) + '\0';
      return entries.get(name)?.object === createHash('sha1').update(header).update(canonical).digest('hex');
    },
    status(name) {
      if (name === '') return null;
      let current = '';
      for (const part of name.split('/')) {
        current = current ? current + '/' + part : part;
        const item = entries.get(current);
        if (!item) return folded.has(current.toLowerCase()) ? 'path-case-mismatch' : 'missing-target';
        if (item.mode === '120000' || item.kind === 'commit') return 'unverified-archive-target';
      }
      return null;
    },
    directory(name) { return name === '' || entries.get(name)?.kind === 'tree'; },
    file(name) { return entries.get(name)?.kind === 'blob' && entries.get(name).mode !== '120000'; },
    read(name) {
      const {object} = entries.get(name);
      if (!blobs.has(object)) blobs.set(object, git(['cat-file', 'blob', object]));
      return blobs.get(object);
    }
  };
}
