import React from 'react';
import type { FileItem } from './types.ts';
import { parseFrontmatter } from './markdownUtils.ts';
import { parseWikiLinkInner, resolveLinkTarget } from './linkResolver.ts';
import { MathExpression } from './MathExpression.tsx';
import { toast } from 'sonner';
import { splitMathSegments } from '@/pages/editor/utils/math.ts';

const CODE_STYLE_PROPERTIES = {
  'background-color': 'backgroundColor',
  color: 'color',
  padding: 'padding',
  'border-radius': 'borderRadius',
} as const;

const parseCodeStyle = (rawStyle: string): React.CSSProperties => {
  const style: React.CSSProperties = {};

  for (const declaration of rawStyle.split(';')) {
    const [rawProperty, ...rawValue] = declaration.split(':');
    const property = CODE_STYLE_PROPERTIES[
      rawProperty?.trim().toLowerCase() as keyof typeof CODE_STYLE_PROPERTIES
    ];
    const value = rawValue.join(':').trim();
    if (property && value) style[property] = value;
  }

  return style;
};

const parseHtmlCodeTag = (text: string) => {
  const match = text.match(
    /^<code(?:\s+style=(?:"([^"]*)"|'([^']*)'))?\s*>([\s\S]*?)<\/code>$/i
  );
  if (!match) return null;

  return { content: match[3], style: parseCodeStyle(match[1] ?? match[2] ?? '') };
};

export interface FormattedInlineTextProps {
  text: string;
  files: FileItem[];
  currentFile: FileItem;
  onWikiLinkClick: (target: string) => void;
  onWikiLinkHover: (target: string, e: React.MouseEvent) => void;
  onWikiLinkLeave: () => void;
  onTagClick?: (tag: string) => void;
}

export const FormattedInlineText: React.FC<FormattedInlineTextProps> = ({
  text,
  files,
  currentFile,
  onWikiLinkClick,
  onWikiLinkHover,
  onWikiLinkLeave,
  onTagClick,
}) => {
  const { frontmatter } = parseFrontmatter(currentFile.content);

  // Parse inline tokens:
  // 1. Wiki-links [[target|alias]] or [[target#heading]] or [[target]]
  // 2. Dynamic variables {{var}}
  // 3. Bold **text**
  // 4. Italic *text* or _text_
  // 5. Code `text`
  // 6. Strikethrough ~~text~~
  // 7. Standard links [label](target)
  // 8. Math $...$ and $$...$$
  // 9. Tags #tag
  const tokenRegex = /(<code(?:\s+style=(?:"[^"]*"|'[^']*'))?\s*>.*?<\/code>|`[^`]*`|(?<!\\)\$\$[^$]+\$\$|(?<!\\)\$(?:\\.|[^$\\\n])+\$|\[\[.*?\]\]|(?<!!)\[[^\]]+\]\([^)]+\)|\{\{.*?\}\}|\*\*.*?\*\*|\*.*?\*|~~.*?~~|(?:^|\s)#[a-zA-Z0-9_\-/]+)/gi;

  const parts = text.split(tokenRegex);

  return (
    <>
      {parts.map((part, i) => {
        if (!part) return null;

        const htmlCode = parseHtmlCodeTag(part);
        if (htmlCode) {
          return (
            <code key={i} className="font-mono" style={htmlCode.style}>
              {htmlCode.content}
            </code>
          );
        }

        if (part.startsWith('$') && part.endsWith('$')) {
          const [math] = splitMathSegments(part);
          if (math?.type === 'math') {
            return <MathExpression key={i} value={math.value} displayMode={math.displayMode} />;
          }
        }

        // 1. Wiki-link [[...]]
        if (part.startsWith('[[') && part.endsWith(']]')) {
          const inner = part.slice(2, -2);
          const { target, label } = parseWikiLinkInner(inner);

          // Check if file exists in workspace
          const exists = Boolean(resolveLinkTarget(files, target));

          return (
            <span
              key={i}
              onClick={(e) => {
                e.stopPropagation();
                onWikiLinkClick(target);
              }}
              onMouseEnter={(e) => onWikiLinkHover(target, e)}
              onMouseLeave={onWikiLinkLeave}
              className={`cursor-pointer px-1 py-0.5 rounded transition-colors inline-flex items-center gap-0.5 font-medium ${
                exists
                  ? 'text-purple-700 dark:text-purple-300 hover:text-purple-900 dark:hover:text-purple-200 bg-purple-100 dark:bg-purple-950/40 hover:bg-purple-200 dark:hover:bg-purple-900/60 underline decoration-purple-500/50 underline-offset-2'
                  : 'text-rose-600 dark:text-rose-400 hover:text-rose-700 dark:hover:text-rose-300 bg-rose-100 dark:bg-rose-950/20 hover:bg-rose-200 dark:hover:bg-rose-900/40 line-through decoration-rose-500'
              }`}
              title={exists ? `Internal link to: ${target}` : `Note "${target}" does not exist (click to create)`}
            >
              {label}
            </span>
          );
        }

        const markdownLink = part.match(/^\[([^\]]+)\]\(([^)]+)\)$/);
        if (markdownLink) {
          const label = markdownLink[1];
          const target = markdownLink[2].trim();
          const base = `file:///${currentFile.path.replace(/\\/g, '/')}`;
          let filePath = '';
          try {
            const fileUrl = new URL(target, base);
            if (fileUrl.protocol === 'file:') {
              filePath = decodeURIComponent(fileUrl.pathname).replace(/^\/(?=[a-z]:\/)/i, '');
            }
          } catch {
            // Keep the label visible even when the destination is malformed.
          }
          const linkedFile =
            files.find((candidate) => candidate.path.replace(/\\/g, '/').toLowerCase() === filePath.toLowerCase()) ??
            resolveLinkTarget(files, target);
          const labelNode = (
            <FormattedInlineText
              text={label}
              files={files}
              currentFile={currentFile}
              onWikiLinkClick={onWikiLinkClick}
              onWikiLinkHover={onWikiLinkHover}
              onWikiLinkLeave={onWikiLinkLeave}
              onTagClick={onTagClick}
            />
          );
          if (linkedFile) {
            return (
              <a
                key={i}
                href={target}
                onClick={(event) => {
                  event.preventDefault();
                  event.stopPropagation();
                  onWikiLinkClick(linkedFile.id);
                }}
                onMouseEnter={(event) => onWikiLinkHover(linkedFile.id, event)}
                onMouseLeave={onWikiLinkLeave}
                className="text-purple-700 dark:text-purple-300 underline underline-offset-2"
                title={target}
              >
                {labelNode}
              </a>
            );
          }
          if (filePath && typeof window !== 'undefined' && window.electronAPI?.openExternal) {
            return (
              <a
                key={i}
                href={target}
                onClick={(event) => {
                  event.preventDefault();
                  event.stopPropagation();
                  void window.electronAPI
                    .openExternal(filePath)
                    .then((error) => {
                      if (error) toast.error(error);
                    })
                    .catch((error: unknown) => {
                      toast.error(error instanceof Error ? error.message : 'Could not open link');
                    });
                }}
                className="text-purple-700 dark:text-purple-300 underline underline-offset-2"
                title={target}
              >
                {labelNode}
              </a>
            );
          }
          if (/^(https?:|mailto:|\/|\.{0,2}\/)/i.test(target)) {
            return (
              <a
                key={i}
                href={target}
                target="_blank"
                rel="noopener noreferrer"
                onClick={(event) => event.stopPropagation()}
                className="text-purple-700 dark:text-purple-300 underline underline-offset-2"
                title={target}
              >
                {labelNode}
              </a>
            );
          }
          return (
            <span key={i} title={target} className="underline decoration-dotted">
              {labelNode}
            </span>
          );
        }

        // 2. Dynamic variable {{var}}
        if (part.startsWith('{{') && part.endsWith('}}')) {
          const varName = part.slice(2, -2).trim();
          let resolvedVal = (frontmatter as Record<string, unknown>)[varName];
          if (varName === 'title') resolvedVal = currentFile.title;
          if (varName === 'today') resolvedVal = new Date().toLocaleDateString();
          const isResolved = resolvedVal !== undefined && resolvedVal !== null;

          return (
            <span
              key={i}
              className={`inline-block px-1.5 py-0.5 rounded font-mono text-[11px] border cursor-help ${
                isResolved
                  ? 'bg-amber-100 dark:bg-amber-950/30 text-amber-800 dark:text-amber-300 border-amber-300 dark:border-amber-600/40'
                  : 'bg-red-100 dark:bg-red-950/30 text-red-800 dark:text-red-300 border-red-300 dark:border-red-600/40'
              }`}
              title={
                isResolved
                  ? `Variable {{${varName}}} = "${String(resolvedVal)}"`
                  : `Unresolved dynamic variable {{${varName}}}`
              }
            >
              {isResolved ? String(resolvedVal) : `{{${varName}}}`}
            </span>
          );
        }

        // 3. Bold **text**
        if (part.startsWith('**') && part.endsWith('**') && part.length >= 4) {
          return (
            <strong key={i} className="font-bold text-foreground">
              <FormattedInlineText
                text={part.slice(2, -2)}
                files={files}
                currentFile={currentFile}
                onWikiLinkClick={onWikiLinkClick}
                onWikiLinkHover={onWikiLinkHover}
                onWikiLinkLeave={onWikiLinkLeave}
                onTagClick={onTagClick}
              />
            </strong>
          );
        }

        // 4. Strikethrough ~~text~~
        if (part.startsWith('~~') && part.endsWith('~~') && part.length >= 4) {
          return (
            <del key={i} className="line-through text-muted-foreground">
              {part.slice(2, -2)}
            </del>
          );
        }

        // 5. Italic *text*
        if (part.startsWith('*') && part.endsWith('*') && part.length >= 2) {
          return (
            <em key={i} className="italic text-foreground/90">
              {part.slice(1, -1)}
            </em>
          );
        }

        // 6. Inline code `text`
        if (part.startsWith('`') && part.endsWith('`') && part.length >= 2) {
          return (
            <code
              key={i}
              className="bg-muted text-purple-700 dark:text-purple-300 font-mono text-[12px] px-1.5 py-0.5 rounded border border-border"
            >
              {part.slice(1, -1)}
            </code>
          );
        }

        // 7. Tag #tag
        const tagMatch = part.match(/^(\s*)#([a-zA-Z0-9_\-/]+)$/);
        if (tagMatch) {
          const prefixSpace = tagMatch[1];
          const tag = tagMatch[2];
          return (
            <React.Fragment key={i}>
              {prefixSpace}
              <span
                onClick={(e) => {
                  e.stopPropagation();
                  onTagClick?.(tag);
                }}
                className="cursor-pointer text-[11px] font-medium text-purple-700 dark:text-purple-300 bg-purple-100 dark:bg-purple-950/50 hover:bg-purple-200 dark:hover:bg-purple-900/70 border border-purple-300 dark:border-purple-800/40 px-1.5 py-0.5 rounded transition-colors inline-block my-0.5"
              >
                #{tag}
              </span>
            </React.Fragment>
          );
        }

        return <span key={i}>{part}</span>;
      })}
    </>
  );
};
