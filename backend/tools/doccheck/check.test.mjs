import assert from 'node:assert/strict';
import {execFileSync, spawnSync} from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import {test} from 'node:test';
import {evidenceRevision, openEvidence} from './archive.mjs';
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

test('unchanged evidence resolves at its revision and an edited or new page must resolve locally', t => {
  const repo = path.resolve(tool, '../../..');
  const fixture = fs.mkdtempSync(path.join(repo, 'backend/.cache/doccheck-history-'));
  t.after(() => fs.rmSync(fixture, {recursive: true, force: true}));
  execFileSync('git', ['clone', '--quiet', '--local', '--no-checkout', repo, fixture]);
  const page = 'docs/architecture-upgrade/community-evolution/storage-migration.md';
  const stored = execFileSync('git', ['show', evidenceRevision + ':' + page], {cwd: fixture, encoding: 'utf8'});
  const file = path.join(fixture, page);
  fs.mkdirSync(path.dirname(file), {recursive: true});
  fs.writeFileSync(file, stored);
  function check(expectedStatus) {
    const run = spawnSync(process.execPath, [path.join(tool, 'check.mjs'), '--root', fixture], {encoding: 'utf8'});
    assert.equal(run.status, expectedStatus, run.stderr);
    return JSON.parse(fs.readFileSync(path.join(fixture, 'backend/.cache/architecture-evidence/ci/documentation-links.json'))).issues;
  }
  assert.deepEqual(check(0), []);
  const tree = openEvidence(fixture);
  assert.equal(tree.status('backend/extensions/system/mongo/extension.json'), null);
  assert.equal(tree.status('backend/extensions/system/Mongo/extension.json'), 'path-case-mismatch');
  assert.equal(tree.status('backend/extensions/system/mongo/missing.go'), 'missing-target');
  assert.equal(tree.file('backend/extensions/system/mongo/extension.json'), true);
  assert.equal(tree.directory('backend/extensions/system/mongo'), true);
  fs.writeFileSync(file, stored + '\nNew evidence.\n');
  assert.ok(check(1).some(issue => issue.from === page && issue.reason === 'missing-target'));
  fs.writeFileSync(file, stored);
  fs.writeFileSync(path.join(fixture, 'New.md'), '[pool](backend/extensions/system/mongo/extension.json)\n');
  assert.deepEqual(check(1).map(issue => [issue.from, issue.reason]), [['New.md', 'missing-target']]);
});

test('same-repository permalinks verify the revision, object kind, exact case and line range', t => {
  const cache = path.resolve(tool, '../../.cache');
  fs.mkdirSync(cache, {recursive: true});
  const dir = fs.mkdtempSync(path.join(cache, 'doccheck-permalink-'));
  t.after(() => fs.rmSync(dir, {recursive: true, force: true}));
  const git = (...args) => execFileSync('git', args, {cwd: dir, encoding: 'utf8'}).trim();
  git('init', '--quiet');
  fs.mkdirSync(path.join(dir, 'src'));
  fs.writeFileSync(path.join(dir, 'src/original.go'), 'package original\n\nconst marker = 1\n');
  git('add', 'src');
  git('-c', 'user.name=Fixture', '-c', 'user.email=reader@localhost', '-c', 'commit.gpgsign=false', 'commit', '-qm', 'source');
  const ref = git('rev-parse', 'HEAD');
  fs.rmSync(path.join(dir, 'src'), {recursive: true});
  const base = 'https://github.com/reina0721/dokidoki/';
  const cases = [
    ['blob/' + ref + '/src/original.go#L1-L3', null],
    ['tree/' + ref + '/src', null],
    ['blob/' + ref + '/src/original.go#L4', 'invalid-source-line'],
    ['blob/' + ref + '/src/Original.go', 'path-case-mismatch'],
    ['tree/' + ref + '/src/original.go', 'archive-object-kind'],
    ['blob/' + ref + '/src/missing.go', 'missing-target'],
    ['blob/' + 'f'.repeat(40) + '/src/original.go', 'missing-archive-revision'],
  ];
  fs.writeFileSync(path.join(dir, 'README.md'), cases.map(([link]) => '[source](' + base + link + ')').join('\n\n'));
  const result = spawnSync(process.execPath, [path.join(tool, 'check.mjs'), '--root', dir], {encoding: 'utf8'});
  assert.equal(result.status, 1, result.stderr);
  const report = JSON.parse(fs.readFileSync(path.join(dir, 'backend/.cache/architecture-evidence/ci/documentation-links.json'), 'utf8'));
  assert.deepEqual(report.issues.map(x => x.reason), cases.map(x => x[1]).filter(Boolean));
});
