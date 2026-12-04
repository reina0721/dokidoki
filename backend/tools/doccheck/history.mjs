import {execFileSync} from 'node:child_process';

// The repository named in these links is fixed even when a clone uses a fork
// or local filesystem as its remote. Other sites keep ordinary external-link semantics.
const permanent = /^https:\/\/github\.com\/reina0721\/dokidoki\/(blob|tree)\/([0-9a-f]{40})\/([^?#]+)(?:#(.*))?$/;

export function historicalLinks(root, markdown) {
  const trees = new Map();
  const lines = new Map();
  const headings = new Map();
  const git = (...args) => execFileSync('git', args, {cwd:root, encoding:'utf8', env:{...process.env,GIT_NO_LAZY_FETCH:'1',GIT_NO_REPLACE_OBJECTS:'1'}, stdio:['ignore','pipe','pipe'], maxBuffer:32*1024*1024});
  function tree(revision) {
    if (!trees.has(revision)) {
      let entries;
      try {
        if (git('cat-file','-t', revision).trim() === 'commit') {
          entries = new Map();
          for (const raw of git('ls-tree','-rzt','--full-tree',revision).split('\0')) {
            if (!raw) continue;
            const tab = raw.indexOf('\t');
            const [mode,kind,object] = raw.slice(0,tab).split(' ');
            entries.set(raw.slice(tab+1), {mode,kind,object});
          }
        }
      } catch (err) {
        if (err.status !== 128) throw err;
      }
      trees.set(revision,entries);
    }
    return trees.get(revision);
  }
  return target => {
    const match = permanent.exec(target);
    if (!match) return null;
    const [,kind,revision,encoded,hash] = match;
    let to, fragment;
    try {
      to = decodeURIComponent(encoded);
      fragment = decodeURIComponent(hash ?? '');
    } catch { return {reason:'invalid-percent-encoding'}; }
    const entries = tree(revision);
    const problem = reason => ({revision,to,fragment,reason});
    if (!entries) return problem('missing-historical-commit');
    const file = entries.get(to);
    if (!file || file.kind !== kind || file.mode === '120000') return problem('historical-target-type-or-path');
    if (fragment) {
      const readme = kind==='tree' ? entries.get(to+'/README.md') : null;
      if (readme?.kind==='blob' || kind==='blob' && /\.md$/i.test(to)) {
        const source = readme ?? file;
        if (!headings.has(source.object)) headings.set(source.object,markdown(git('cat-file','blob',source.object)).ids);
        if (!headings.get(source.object).has(fragment)) return problem('missing-historical-markdown-anchor');
      } else {
        const range = /^L([1-9]\d*)(?:-L([1-9]\d*))?$/.exec(fragment);
        if (kind !== 'blob' || !range) return problem('invalid-historical-line');
        if (!lines.has(file.object)) {
          const source = git('cat-file','blob',file.object);
          const count = source ? source.split('\n').length - Number(source.endsWith('\n')) : 0;
          lines.set(file.object,count);
        }
        const first = Number(range[1]), last = Number(range[2] ?? range[1]);
        if (last<first || last>lines.get(file.object)) return problem('invalid-historical-line');
      }
    }
    return {};
  };
}
