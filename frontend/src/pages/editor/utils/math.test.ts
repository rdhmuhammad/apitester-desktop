import assert from 'node:assert/strict';
import test from 'node:test';
import { readMathBlock, splitMathSegments } from './math.ts';
import { formatMarkdownTable, parseMarkdownTable } from '../components/obsidian/markdownUtils.ts';

test('renders the document math while leaving code and escaped dollars alone', () => {
  const segments = splitMathSegments('Error $<0.01 \\text{ mm}$, `code $x$`, and \\$5');
  assert.deepEqual(segments, [
    { type: 'text', value: 'Error ' },
    { type: 'math', value: '<0.01 \\text{ mm}', displayMode: false },
    { type: 'text', value: ', `code $x$`, and \\$5' },
  ]);
});

test('reads an Obsidian display math block', () => {
  assert.deepEqual(readMathBlock(['Before', '$$', 'L_1 = L_2', '$$', 'After'], 1), {
    value: 'L_1 = L_2',
    endLine: 3,
  });
});

test('keeps links, wiki links, and formulas intact in table cells', () => {
  const headers = ['Bold', 'Math', 'Link', 'Wiki'];
  const row = ['**yes**', '$a|b$', '[doc](path|variant)', '[[note|alias]]'];
  const markdown = formatMarkdownTable(headers, [row]);
  const parsed = parseMarkdownTable(markdown.split('\n'));
  assert.equal(parsed.isValid, true);
  assert.deepEqual(parsed.headers, headers);
  assert.deepEqual(parsed.rows, [row]);
});
