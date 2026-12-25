import assert from "node:assert/strict"
import test from "node:test"
import {nextGraphQLBody, readGraphQLBody, withBodyMode} from "./graphqlBody.ts"
import {getJsonTemplateDiagnostic, maskJsonPlaceholders} from "../../../hooks/useCodeDiagnostic.ts"

test("reads a Postman GraphQL body", () => {
    assert.deepEqual(
        readGraphQLBody({mode: "graphql", graphql: {query: "{ me { id } }", variables: "{\"a\":1}"}}),
        {query: "{ me { id } }", variables: "{\"a\":1}"},
    )
})

test("reads object variables as indented JSON and keeps the operation name", () => {
    assert.deepEqual(
        readGraphQLBody({mode: "graphql", graphql: {query: "query A { a }", variables: {id: 1}, operationName: " A "}}),
        {query: "query A { a }", variables: "{\n  \"id\": 1\n}", operationName: "A"},
    )
})

test("reads a missing or non-GraphQL body as empty", () => {
    assert.deepEqual(readGraphQLBody(undefined), {query: "", variables: ""})
    assert.deepEqual(readGraphQLBody({mode: "raw", raw: "{}"}), {query: "", variables: ""})
})

test("switching modes keeps the other modes' content and re-enables the body", () => {
    const base = {mode: "raw" as const, raw: "{\"x\":1}", graphql: {query: "{ a }", variables: ""}, disabled: true}
    const next = withBodyMode(base, "graphql", {graphql: {query: "{ b }", variables: ""}})
    assert.deepEqual(next, {mode: "graphql", raw: "{\"x\":1}", graphql: {query: "{ b }", variables: ""}})
})

test("operation name: undefined keeps, empty clears, value sets", () => {
    const prev = {mode: "graphql" as const, graphql: {query: "query A { a } query B { b }", variables: "", operationName: "B"}}
    assert.equal(nextGraphQLBody(prev, {query: "q", variables: ""}).operationName, "B")
    assert.equal(nextGraphQLBody(prev, {query: "q", variables: "", operationName: ""}).operationName, undefined)
    assert.equal(nextGraphQLBody(prev, {query: "q", variables: "", operationName: "A"}).operationName, "A")
})

test("masks placeholders outside strings only, keeping positions", () => {
    const src = "{\"id\": {{id}}, \"name\": \"{{name}}\"}"
    const masked = maskJsonPlaceholders(src)
    assert.equal(masked.length, src.length)
    assert.equal(masked, "{\"id\": \"    \", \"name\": \"{{name}}\"}")
    assert.deepEqual(JSON.parse(masked), {id: "    ", name: "{{name}}"})
})

test("masking respects escaped quotes inside strings", () => {
    const src = "{\"a\": \"x\\\"{{y}}\", \"b\": {{b}}}"
    assert.doesNotThrow(() => JSON.parse(maskJsonPlaceholders(src)))
})

test("template diagnostic accepts placeholders and still flags real errors", () => {
    assert.equal(getJsonTemplateDiagnostic("{\"id\": {{id}}}"), null)
    assert.equal(getJsonTemplateDiagnostic(""), null)
    assert.notEqual(getJsonTemplateDiagnostic("{\"id\": }"), null)
})

test("subscriptionUrl is read, kept when omitted and cleared with an empty string", () => {
    const previous = {mode: "graphql" as const, graphql: {query: "subscription { a }", variables: "", subscriptionUrl: " wss://rt.test/ws "}}
    assert.equal(readGraphQLBody(previous).subscriptionUrl, "wss://rt.test/ws")
    assert.deepEqual(nextGraphQLBody(previous, {query: "subscription { b }", variables: ""}), {query: "subscription { b }", variables: "", subscriptionUrl: "wss://rt.test/ws"})
    assert.deepEqual(nextGraphQLBody(previous, {query: "q", variables: "", subscriptionUrl: "/ws"}), {query: "q", variables: "", subscriptionUrl: "/ws"})
    assert.deepEqual(nextGraphQLBody(previous, {query: "q", variables: "", subscriptionUrl: ""}), {query: "q", variables: ""})
})
