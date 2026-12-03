export type MathSegment =
  | { type: 'text'; value: string }
  | { type: 'math'; value: string; displayMode: boolean };

export const splitMathSegments = (source: string): MathSegment[] => {
  const segments: MathSegment[] = [];
  let start = 0;
  let index = 0;

  while (index < source.length) {
    if (source[index] === '\\') {
      index += 2;
      continue;
    }
    if (source[index] === '`') {
      const ticks = source.slice(index).match(/^`+/)?.[0] ?? '`';
      const end = source.indexOf(ticks, index + ticks.length);
      index = end < 0 ? index + ticks.length : end + ticks.length;
      continue;
    }
    if (source[index] !== '$') {
      index++;
      continue;
    }

    const delimiter = source[index + 1] === '$' ? '$$' : '$';
    let end = index + delimiter.length;
    while (end < source.length) {
      if (source[end] === '\\') {
        end += 2;
        continue;
      }
      if (delimiter === '$' && source[end] === '\n') break;
      if (source.startsWith(delimiter, end)) break;
      end++;
    }
    const value = source.slice(index + delimiter.length, end);
    if (
      !source.startsWith(delimiter, end) ||
      !value.trim() ||
      (delimiter === '$' && /^\s|\s$/.test(value))
    ) {
      index += delimiter.length;
      continue;
    }
    if (start < index) segments.push({ type: 'text', value: source.slice(start, index) });
    segments.push({ type: 'math', value, displayMode: delimiter === '$$' });
    index = end + delimiter.length;
    start = index;
  }
  if (start < source.length) segments.push({ type: 'text', value: source.slice(start) });
  return segments;
};

export const readMathBlock = (
  lines: string[],
  start: number
): { value: string; endLine: number } | null => {
  const first = lines[start]?.trim();
  if (!first?.startsWith('$$')) return null;
  const opening = first.slice(2);
  const sameLineEnd = opening.indexOf('$$');
  if (sameLineEnd >= 0) {
    if (opening.slice(sameLineEnd + 2).trim()) return null;
    return { value: opening.slice(0, sameLineEnd).trim(), endLine: start };
  }

  const parts = [opening];
  for (let index = start + 1; index < lines.length; index++) {
    const end = lines[index].indexOf('$$');
    if (end >= 0) {
      if (lines[index].slice(end + 2).trim()) return null;
      parts.push(lines[index].slice(0, end));
      return { value: parts.join('\n').trim(), endLine: index };
    }
    parts.push(lines[index]);
  }
  return null;
};
