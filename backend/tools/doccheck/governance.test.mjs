import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { validateGovernance } from './governance.mjs';

const toolDir = path.dirname(fileURLToPath(import.meta.url));

test('governance validates controlled locations, SKILL.md frontmatter, ADR/Plan skeletons, and budgets', t => {
  const cache = path.resolve(toolDir, '../../.cache');
  fs.mkdirSync(cache, { recursive: true });
  const root = fs.mkdtempSync(path.join(cache, 'docgov-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  fs.mkdirSync(path.join(root, 'backend/docs'), { recursive: true });

  // 1. Negative control: stray root docs/ and adhoc subdir rejected when legacy tree is absent.
  assert.deepEqual(
    validateGovernance(root, 'docs/stray.md', '# Stray\n').map(i => i.reason),
    ['ungoverned-doc-location']
  );
  assert.deepEqual(
    validateGovernance(root, 'backend/docs/random-folder/note.md', '# Stray\n').map(i => i.reason),
    ['ungoverned-doc-location']
  );

  // 2. SKILL.md positive & negative controls.
  const validSkill = `---\nname: dokidoki-sample\ndescription: Use when testing skill frontmatter validation in dokidoki.\n---\n\n# Sample\n`;
  assert.deepEqual(validateGovernance(root, '.agents/skills/dokidoki-sample/SKILL.md', validSkill), []);
  assert.deepEqual(
    validateGovernance(root, '.agents/skills/wrong-dir/SKILL.md', validSkill).map(i => i.reason),
    ['skill-name-mismatch']
  );
  assert.deepEqual(
    validateGovernance(root, '.agents/skills/dokidoki-sample/SKILL.md', '# No frontmatter\n').map(i => i.reason),
    ['invalid-skill-frontmatter']
  );

  // 3. Dated Plan skeleton positive & negative controls.
  const validPlan = `# Plan: Seam Split\n\nStatus: proposed\n\n## Problem\nx\n## Proposal\nx\n## Write & Seam Scopes\nx\n## Alternatives considered\nx\n## Verification\nx\n## Risks\nx\n`;
  assert.deepEqual(validateGovernance(root, 'backend/docs/plans/2026-12-04-seam-split.md', validPlan), []);
  const missingAltPlan = validPlan.replace('## Alternatives considered\nx\n', '');
  assert.deepEqual(
    validateGovernance(root, 'backend/docs/plans/2026-12-04-seam-split.md', missingAltPlan).map(i => i.reason),
    ['missing-plan-section']
  );

  // 4. Dated ADR implemented vs spec-residue negative control.
  const validAdr = `# ADR: Event Bus\n\nStatus: implemented\n\n## Problem\nx\n## Decision\nx\n## Alternatives considered\nx\n## Consequences\nx\n`;
  assert.deepEqual(validateGovernance(root, 'backend/docs/changelog/adr/2026-12-04-event-bus.md', validAdr), []);
  const residueAdr = validAdr + '\n## Migration plan\nleftover future tense\n';
  assert.deepEqual(
    validateGovernance(root, 'backend/docs/changelog/adr/2026-12-04-event-bus.md', residueAdr).map(i => i.reason),
    ['implemented-adr-spec-residue']
  );

  // 5. Rejected ADR requires one-line rejection reason.
  const rejectedNoReason = `# ADR: Global Singleton\n\nStatus: rejected\n\n## Problem\nx\n## Alternatives considered\nx\n`;
  assert.deepEqual(
    validateGovernance(root, 'backend/docs/changelog/adr/2026-12-04-singleton.md', rejectedNoReason).map(i => i.reason),
    ['invalid-adr-status']
  );
  const rejectedWithReason = rejectedNoReason.replace('Status: rejected', 'Status: rejected — violates microkernel instance isolation');
  assert.deepEqual(validateGovernance(root, 'backend/docs/changelog/adr/2026-12-04-singleton.md', rejectedWithReason), []);

  // 6. Entry-doc character budget negative control.
  assert.deepEqual(
    validateGovernance(root, 'README.md', 'a'.repeat(101), { 'README.md': { maxChars: 100 } }).map(i => i.reason),
    ['doc-budget-exceeded']
  );
});
