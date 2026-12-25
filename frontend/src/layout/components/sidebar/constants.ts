export const methodColorClass: Record<string, string> = {
    GET: "text-emerald-600",
    POST: "text-amber-600",
    PUT: "text-blue-600",
    PATCH: "text-violet-600",
    DELETE: "text-red-600",
    WS: "text-indigo-600",
    IO: "text-violet-600",
    GQL: "text-pink-600",
};

export type RequestLabel = "GET" | "POST" | "PUT" | "PATCH" | "DELETE" | "WS" | "IO" | "GQL"

/**
 * The label shown for a request in the sidebar, drag preview and tabs:
 * WS / IO for socket requests, GQL for GraphQL bodies (still the HTTP
 * method on the wire), otherwise the HTTP method.
 */
export const requestLabel = (node: {type?: string; method?: string; bodyMode?: string}): RequestLabel => {
    if (node.type === "websocket") return "WS"
    if (node.type === "socketio") return "IO"
    if (node.bodyMode === "graphql") return "GQL"
    return ((node.method || "GET").toUpperCase()) as RequestLabel
};
