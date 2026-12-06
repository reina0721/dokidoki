import fs from 'node:fs';
import path from 'node:path';

const colocatedDocRe = /^(?:README\.md|AGENTS\.md|(?:web|console)\/README\.md|backend\/README\.md|backend\/(?:cmd|extensions)\/README\.md|backend\/(?:tools|tests)\/(?:[^/]+\/)*README\.md)$/;
const backendDocRe = /^backend\/docs\/(?:README\.md|(?:architecture|specs|guides|plans|changelog)\/[a-z0-9][a-z0-9-]*\.md|changelog\/(?:adr|upgrades|postmortem)\/[a-z0-9][a-z0-9-]*\.md)$/;
const agentAssetRe = /^\.agents\/(?:templates\/AGENTS\.md|skills\/([a-z0-9]+(?:-[a-z0-9]+)*)\/(?:SKILL\.md|(?:references|templates)\/[a-z0-9][a-z0-9-]*\.md))$/;

const datedPlanRe = /^backend\/docs\/plans\/\d{4}-\d{2}-\d{2}-[a-z0-9-]+\.md$/;
const datedAdrRe = /^backend\/docs\/changelog\/adr\/\d{4}-\d{2}-\d{2}-[a-z0-9-]+\.md$/;
const upgradeDocRe = /^backend\/docs\/changelog\/upgrades\/[a-z0-9][a-z0-9-]*\.md$/;
const postmortemDocRe = /^backend\/docs\/changelog\/postmortem\/[a-z0-9][a-z0-9-]*\.md$/;

export function loadBudgets(toolDir) {
  const budgetFile = path.join(toolDir, 'budgets.json');
  if (!fs.existsSync(budgetFile)) return {};
  return JSON.parse(fs.readFileSync(budgetFile, 'utf8'));
}

export function isIgnoredAgentRuntimePath(relPath) {
  return relPath.startsWith('.agents/worktrees/') || relPath.startsWith('.agents/scratch/');
}

function parseFrontmatter(text, parseYaml) {
  if (typeof parseYaml !== 'function') {
    throw new Error('validateGovernance requires options.parseYaml for SKILL.md frontmatter');
  }
  const match = /^---\n([\s\S]*?)\n---(?:\n|$)/.exec(text);
  if (!match) return null;
  let parsed;
  try {
    parsed = parseYaml(match[1]);
  } catch {
    return null;
  }
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return null;
  return parsed;
}

function extractH2HeadingsFromTokens(tokens) {
  if (!Array.isArray(tokens)) {
    throw new Error('validateGovernance requires options.tokens from markdown-it');
  }
  const headings = [];
  for (let i = 0; i < tokens.length; i++) {
    const token = tokens[i];
    if (token.type === 'heading_open' && token.tag === 'h2' && token.level === 0) {
      const inline = tokens[i + 1];
      if (inline && inline.type === 'inline') {
        headings.push(inline.content.trim());
      }
    }
  }
  return headings;
}

export function validateGovernance(root, relPath, rawSource, budgets = {}, options = {}) {
  const issues = [];
  if (isIgnoredAgentRuntimePath(relPath)) return issues;

  const text = rawSource.replaceAll('\r\n', '\n');
  const enforceModernPlacement =
    fs.existsSync(path.join(root, 'backend/docs')) &&
    !fs.existsSync(path.join(root, 'docs/architecture-upgrade'));

  // 1. Controlled Markdown location check (active whenever modern backend/docs hub owns repository docs,
  // and always enforced for any path under .agents/).
  if (relPath.startsWith('.agents/') && !agentAssetRe.test(relPath)) {
    issues.push({ from: relPath, line: 1, reason: 'ungoverned-doc-location' });
    return issues;
  }
  if (enforceModernPlacement) {
    const validPlacement =
      colocatedDocRe.test(relPath) ||
      backendDocRe.test(relPath) ||
      agentAssetRe.test(relPath);
    if (!validPlacement) {
      issues.push({ from: relPath, line: 1, reason: 'ungoverned-doc-location' });
      return issues;
    }
  }

  // 2. Entry-document character budget check.
  const budget = budgets[relPath];
  if (budget && typeof budget.maxChars === 'number' && [...text].length > budget.maxChars) {
    issues.push({
      from: relPath,
      line: 1,
      reason: 'doc-budget-exceeded',
      fragment: `${[...text].length}>${budget.maxChars}`,
    });
  }

  // 3. SKILL.md frontmatter & directory-name parity check.
  const skillMatch = /^\.agents\/skills\/([a-z0-9]+(?:-[a-z0-9]+)*)\/SKILL\.md$/.exec(relPath);
  if (skillMatch) {
    const dirName = skillMatch[1];
    const fm = parseFrontmatter(text, options.parseYaml);
    const name = fm && typeof fm.name === 'string' ? fm.name.trim() : '';
    const desc = fm && typeof fm.description === 'string' ? fm.description.trim() : '';
    if (!name || desc.length < 20) {
      issues.push({ from: relPath, line: 1, reason: 'invalid-skill-frontmatter' });
    } else if (name !== dirName) {
      issues.push({ from: relPath, line: 2, reason: 'skill-name-mismatch', fragment: name });
    }
    return issues;
  }

  const headings = extractH2HeadingsFromTokens(options.tokens);
  const topLines = text.split('\n').slice(0, 8);

  // 4. Dated sharded proposal check (backend/docs/plans/YYYY-MM-DD-*.md).
  if (datedPlanRe.test(relPath)) {
    const statusLine = topLines.find(l => l.startsWith('Status: '));
    if (!statusLine || (statusLine !== 'Status: proposed' && statusLine !== 'Status: active')) {
      issues.push({ from: relPath, line: 3, reason: 'invalid-plan-status' });
    }
    for (const req of ['Problem', 'Proposal', 'Write & Seam Scopes', 'Alternatives considered', 'Verification', 'Risks']) {
      if (!headings.includes(req)) {
        issues.push({ from: relPath, line: 1, reason: 'missing-plan-section', fragment: req });
      }
    }
  }

  // 5. Dated ADR check (backend/docs/changelog/adr/YYYY-MM-DD-*.md).
  if (datedAdrRe.test(relPath)) {
    const statusLine = topLines.find(l => l.startsWith('Status: '));
    const isImplemented = statusLine === 'Status: implemented';
    const isRejected = statusLine && /^Status: rejected — \S+/.test(statusLine);
    if (!isImplemented && !isRejected) {
      issues.push({ from: relPath, line: 3, reason: 'invalid-adr-status' });
    }
    for (const common of ['Problem', 'Alternatives considered']) {
      if (!headings.includes(common)) {
        issues.push({ from: relPath, line: 1, reason: 'missing-adr-section', fragment: common });
      }
    }
    if (isImplemented) {
      for (const req of ['Decision', 'Consequences']) {
        if (!headings.includes(req)) {
          issues.push({ from: relPath, line: 1, reason: 'missing-adr-section', fragment: req });
        }
      }
      for (const forbidden of ['Proposal', 'Plan', 'Migration plan', 'Acceptance criteria']) {
        if (headings.includes(forbidden)) {
          issues.push({ from: relPath, line: 1, reason: 'implemented-adr-spec-residue', fragment: forbidden });
        }
      }
    }
  }

  // 6. Upgrade guide check (backend/docs/changelog/upgrades/*.md).
  if (upgradeDocRe.test(relPath)) {
    for (const req of ['变更', '迁移', '回切与双向兼容']) {
      if (!headings.includes(req)) {
        issues.push({ from: relPath, line: 1, reason: 'missing-upgrade-section', fragment: req });
      }
    }
    const tokens = text.trim().split(/\s+/).filter(Boolean).length;
    if (tokens > 500 || [...text].length > 2500) {
      issues.push({ from: relPath, line: 1, reason: 'doc-budget-exceeded' });
    }
  }

  // 7. Systemic postmortem check (backend/docs/changelog/postmortem/*.md).
  if (postmortemDocRe.test(relPath)) {
    for (const req of ['执行摘要', '根因与逃逸路径', '永久防护措施']) {
      if (!headings.includes(req)) {
        issues.push({ from: relPath, line: 1, reason: 'missing-postmortem-section', fragment: req });
      }
    }
  }

  return issues;
}
