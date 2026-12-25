/** The body type picked in the editor. "graphql" is sent as application/json. */
export type ContentType = "application/json" | "multipart/form-data" | "graphql"

/** The Content-Type header value sent for a body type. */
export const contentTypeHeaderValue = (type: ContentType): string =>
    type === "graphql" ? "application/json" : type
