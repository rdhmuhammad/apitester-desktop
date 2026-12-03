import { useEffect, useRef } from 'react';
import katex from 'katex';

interface MathExpressionProps {
  value: string;
  displayMode?: boolean;
}

export const MathExpression = ({ value, displayMode = false }: MathExpressionProps) => {
  const elementRef = useRef<HTMLSpanElement>(null);

  useEffect(() => {
    if (elementRef.current) {
      katex.render(value, elementRef.current, { displayMode, throwOnError: false, trust: false });
    }
  }, [value, displayMode]);

  return (
    <span
      ref={elementRef}
      className={displayMode ? 'block overflow-x-auto py-2' : 'inline-block align-baseline'}
      aria-label={value}
    />
  );
};
