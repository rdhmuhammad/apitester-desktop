import { useMemo } from "react"
import { linter } from "@codemirror/lint"
import type { Extension } from "@codemirror/state"
import type { CodeDiagnostic, CodeDiagnosticOptions } from "@/types/codeEditor"

export function getJavaScriptDiagnostic(
    value: string,
    globals: string[] = ["response", "pm"]
): CodeDiagnostic | null {
    if (!value.trim()) return null

    try {
        new Function(...globals, value)
        return null
    } catch (error) {
        let err = error
        if (err instanceof SyntaxError && /await/i.test(err.message)) {
            try {
                new Function(...globals, `(async () => {\n${value}\n})`)
                return null
            } catch (asyncError) {
                err = asyncError
            }
        }

        const message = err instanceof Error ? err.message : "Invalid JavaScript"
        const positionMatch = /position (\d+)/i.exec(message)
        const lineMatch = /line (\d+)/i.exec(message)
        const tokenMatch = /Unexpected (?:token|identifier)\s+['"]?([^'"\s]+)['"]?/i.exec(message)

        let from = 0
        if (positionMatch) {
            const position = Number(positionMatch[1])
            from = Math.min(position, Math.max(value.length - 1, 0))
        } else if (lineMatch) {
            const lineNum = Number(lineMatch[1])
            const lines = value.split("\n")
            let charCount = 0
            for (let i = 0; i < Math.min(lineNum - 1, lines.length); i++) {
                charCount += lines[i].length + 1
            }
            from = Math.min(charCount, Math.max(value.length - 1, 0))
        } else if (tokenMatch && tokenMatch[1]) {
            const token = tokenMatch[1]
            const idx = value.lastIndexOf(token)
            from = idx !== -1 ? idx : Math.max(value.length - 1, 0)
        } else {
            from = Math.max(value.length - 1, 0)
        }

        return {
            from,
            to: Math.min(from + 1, value.length),
            severity: "error",
            message,
        }
    }
}

export function getJsonDiagnostic(value: string): CodeDiagnostic | null {
    if (!value.trim()) return null

    try {
        JSON.parse(value)
        return null
    } catch (error) {
        const message = error instanceof Error ? error.message : "Invalid JSON"
        const positionMatch = /position (\d+)/i.exec(message)
        const position = positionMatch ? Number(positionMatch[1]) : value.length - 1
        const from = Math.min(position, Math.max(value.length - 1, 0))

        return {
            from,
            to: Math.min(from + 1, value.length),
            severity: "error",
            message,
        }
    }
}

/**
 * Replaces each {{placeholder}} that sits outside a JSON string with a
 * same-length JSON string, so `{"id": {{id}}}` parses while error positions
 * still point at the right characters. Placeholders inside strings are left
 * alone; they are already valid JSON.
 */
export function maskJsonPlaceholders(value: string): string {
    let out = ""
    let inString = false
    for (let i = 0; i < value.length; i++) {
        const ch = value[i]
        if (inString) {
            out += ch
            if (ch === "\\" && i + 1 < value.length) {
                out += value[++i]
            } else if (ch === '"') {
                inString = false
            }
            continue
        }
        if (ch === '"') {
            inString = true
            out += ch
            continue
        }
        if (ch === "{" && value[i + 1] === "{") {
            const end = value.indexOf("}}", i + 2)
            if (end !== -1 && !value.slice(i + 2, end).includes("\n")) {
                const len = end + 2 - i
                out += '"' + " ".repeat(len - 2) + '"'
                i = end + 1
                continue
            }
        }
        out += ch
    }
    return out
}

export function getJsonTemplateDiagnostic(value: string): CodeDiagnostic | null {
    return getJsonDiagnostic(maskJsonPlaceholders(value))
}

const diagnose = (language: CodeDiagnosticOptions["language"], value: string, globals: string[]) => {
    if (language === "json") return getJsonDiagnostic(value)
    if (language === "json-template") return getJsonTemplateDiagnostic(value)
    return getJavaScriptDiagnostic(value, globals)
}

export function useCodeDiagnostic(
    value: string,
    options: CodeDiagnosticOptions
): {
    diagnostic: CodeDiagnostic | null
    linterExtension: Extension
} {
    const { language, globals, delay = 200 } = options
    const globalsKey = globals ? globals.join(",") : "response,pm"

    const stableGlobals = useMemo(
        () => (globalsKey ? globalsKey.split(",") : ["response", "pm"]),
        [globalsKey]
    )

    const diagnostic = useMemo(() => diagnose(language, value, stableGlobals), [language, stableGlobals, value])

    const linterExtension = useMemo(() => {
        return linter(
            (view) => {
                const diag = diagnose(language, view.state.doc.toString(), stableGlobals)
                return diag ? [diag] : []
            },
            { delay }
        )
    }, [delay, language, stableGlobals])

    return { diagnostic, linterExtension }
}
