import assert from 'node:assert/strict';
import {execFileSync, spawnSync} from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import {test} from 'node:test';
import {fileURLToPath} from 'node:url';

const tool = path.dirname(fileURLToPath(import.meta.url));
test('clean checkout validates exact targets, repeated heading slugs and pinned reference files', t => {
  const cache = path.resolve(tool, '../../.cache');
  fs.mkdirSync(cache, {recursive: true});
  const fixture = fs.mkdtempSync(path.join(cache, 'doccheck-test-'));
  t.after(() => fs.rmSync(fixture, {recursive: true, force: true}));
  execFileSync('git', ['init', '--quiet', fixture]);
  execFileSync('git', ['-c','user.name=Fixture','-c','user.email=fixture@localhost','-c','commit.gpgsign=false','commit','--allow-empty','--quiet','-m','baseline'], {cwd: fixture});
  fs.writeFileSync(path.join(fixture, 'Guide.md'), '# 同名\n\n## 同名\n');
  const source = path.join(fixture, 'README.md');
  function check(expectedExit) {
    const result = spawnSync(process.execPath, [path.join(tool, 'check.mjs'), '--root', fixture], {encoding:'utf8'});
    assert.equal(result.status, expectedExit, result.stderr);
    return JSON.parse(fs.readFileSync(path.join(fixture, 'backend/.cache/architecture-evidence/ci/documentation-links.json'), 'utf8')).issues;
  }
  fs.writeFileSync(source, '[段落](Guide.md#同名-1) [参考](.references/backend/src/common/i18n.ts)\n');
  assert.deepEqual(check(0), []);
  fs.writeFileSync(source, ['[片段](Guide.md#错)', '[大小写](guide.md)', '[目录](Guide.md/child)', '[越界](../outside.md)', '[参考](.references/backend/missing.go)'].join('\n\n'));
  assert.deepEqual(check(1).map(issue => issue.reason), ['missing-markdown-anchor','path-case-mismatch','missing-target','outside-repository','reference-not-verified-at-pinned-revision']);
});

test('same-repository commit permalinks verify Git paths, object kinds, lines and historical headings', t => {
  const cache = path.resolve(tool,'../../.cache');
  fs.mkdirSync(cache,{recursive:true});
  const root = fs.mkdtempSync(path.join(cache,'doccheck-history-'));
  t.after(() => fs.rmSync(root,{recursive:true,force:true}));
  const git = (...args) => execFileSync('git',args,{cwd:root,encoding:'utf8'}).trim();
  git('init','--quiet');
  fs.mkdirSync(path.join(root,'old'));
  fs.writeFileSync(path.join(root,'old','source.go'),'first\nlast\n');
  fs.writeFileSync(path.join(root,'old','README.md'),'# 归档\n\n## 归档\n');
  git('add','old');
  git('-c','user.name=Fixture','-c','user.email=fixture@localhost','-c','commit.gpgsign=false','commit','--quiet','-m','historical');
  const commit = git('rev-parse','HEAD');
  fs.rmSync(path.join(root,'old'),{recursive:true});
  const base = 'https://github.com/reina0721/dokidoki/';
  function check(links, status) {
    fs.writeFileSync(path.join(root,'README.md'),links.map(link=>'[source]('+link+')').join('\n\n'));
    const result = spawnSync(process.execPath,[path.join(tool,'check.mjs'),'--root',root],{encoding:'utf8'});
    assert.equal(result.status,status,result.stderr);
    return JSON.parse(fs.readFileSync(path.join(root,'backend/.cache/architecture-evidence/ci/documentation-links.json'),'utf8'));
  }
  const report = check([base+'blob/'+commit+'/old/source.go#L1-L2',base+'tree/'+commit+'/old#归档-1','https://example.org/other'],0);
  assert.equal(report.totals.historical,2);
  assert.equal(report.totals.external,1);
  const issues = check(['old/source.go',base+'blob/'+commit+'/old/source.go#L3',base+'tree/'+commit+'/old/source.go',base+'blob/'+commit+'/Old/source.go',base+'tree/'+commit+'/old#缺少',base+'blob/'+'1'.repeat(40)+'/old/source.go'],1).issues;
  assert.deepEqual(issues.map(x=>x.reason),['missing-target','invalid-historical-line','historical-target-type-or-path','historical-target-type-or-path','missing-historical-markdown-anchor','missing-historical-commit']);
});
