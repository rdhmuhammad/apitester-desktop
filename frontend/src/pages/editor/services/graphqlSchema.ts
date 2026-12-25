import {rpcInvoke} from "@/rpc/client.ts"
import {toProtoRequestResponse} from "@/rpc/mappers.ts"
import type {GraphQLSchema as ProtoGraphQLSchema} from "../../../../electron/rpc/gen/apitester/v1/runtime.js"
import type {RestRequestResponse} from "@/pages/editor/services/requestConfig.ts"

/** A cached GraphQL schema of one request (BoltDB, never the collection file). */
export interface GraphQLSchemaInfo {
    collectionId: string
    requestId: string
    /** "introspection" (fetched from the server) or "file" (imported; takes priority). */
    source: "introspection" | "file"
    /** The URL it was fetched from, or the imported file's path. */
    origin: string
    /** Unix milliseconds. */
    fetchedAt: number
    /** {"__schema": ...} for buildClientSchema, or "" when sdl is set. */
    introspectionJson: string
    /** Schema definition language for buildSchema, or "" when introspectionJson is set. */
    sdl: string
}

export interface IntrospectionOutcome {
    schema: GraphQLSchemaInfo | null
    /** An isolated failure the user can act on; empty on success. */
    error: string
    statusCode: number
}

export const graphqlSchemaQueryKey = (collectionId: string, requestId: string) =>
    ["graphql-schema", collectionId, requestId] as const

const toSchemaInfo = (schema?: ProtoGraphQLSchema): GraphQLSchemaInfo | null => {
    if (!schema) return null
    return {
        collectionId: schema.collectionId,
        requestId: schema.requestId,
        source: schema.source === "file" ? "file" : "introspection",
        origin: schema.origin,
        fetchedAt: Number(schema.fetchedAt) || 0,
        introspectionJson: schema.introspectionJson,
        sdl: schema.sdl,
    }
}

export const GraphQLSchemaServices = {
    get: async (collectionId: string, requestId: string): Promise<GraphQLSchemaInfo | null> => {
        const res = await rpcInvoke("RuntimeService", "getGraphQlSchema", {collectionId, requestId})
        return toSchemaInfo(res.schema)
    },

    /** Fetches the schema from the server the way Send resolves the request (no scripts). */
    introspect: async (collectionId: string, request: RestRequestResponse, signal?: AbortSignal): Promise<IntrospectionOutcome> => {
        const res = await rpcInvoke(
            "RuntimeService",
            "introspectGraphQl",
            {collectionId, request: toProtoRequestResponse(request)},
            {signal},
        )
        return {schema: toSchemaInfo(res.schema), error: res.error, statusCode: res.statusCode}
    },

    /** Imports an SDL or introspection JSON file; syntax errors reject with line and column. */
    importFile: async (collectionId: string, requestId: string, filePath: string): Promise<{schema: GraphQLSchemaInfo | null; warning: string}> => {
        const res = await rpcInvoke("RuntimeService", "importGraphQlSchema", {collectionId, requestId, filePath})
        return {schema: toSchemaInfo(res.schema), warning: res.warning}
    },

    clear: async (collectionId: string, requestId: string): Promise<void> => {
        await rpcInvoke("RuntimeService", "clearGraphQlSchema", {collectionId, requestId})
    },
}
