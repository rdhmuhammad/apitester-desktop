import assert from "node:assert/strict"
import test from "node:test"
import {buildSchema, getIntrospectionQuery, graphqlSync} from "graphql"
import {
    buildGraphQLSchema,
    describeGraphQLType,
    describeSchemaAge,
    graphqlCompletions,
    graphqlHoverText,
    graphqlRootTypes,
    lintGraphQL,
    namedTypeName,
    operationNameAfterEdit,
    searchGraphQLTypes,
} from "./graphqlSchemaTools.ts"
import type {GraphQLSchemaInfo} from "../services/graphqlSchema.ts"

const SDL = `
"""The root query"""
type Query {
  """Find a user by id"""
  user(id: ID!): User
  users(first: Int = 10, role: Role): [User!]!
  legacy: String @deprecated(reason: "Use user")
}
type Mutation { rename(input: RenameInput!): User }
type Subscription { userChanged: User }
"""A person"""
type User implements Node { id: ID! name: String role: Role }
interface Node { id: ID! }
input RenameInput { id: ID! name: String = "anonymous" }
enum Role { ADMIN USER @deprecated(reason: "Use ADMIN") }
`

const schema = buildSchema(SDL)

const info = (patch: Partial<GraphQLSchemaInfo>): GraphQLSchemaInfo => ({
    collectionId: "c",
    requestId: "r",
    source: "introspection",
    origin: "http://x/graphql",
    fetchedAt: 1,
    introspectionJson: "",
    sdl: "",
    ...patch,
})

test("builds a schema from introspection JSON or SDL, once per cached copy", () => {
    const introspection = graphqlSync({schema, source: getIntrospectionQuery()})
    const fromJson = info({introspectionJson: JSON.stringify({__schema: (introspection.data as {__schema: unknown}).__schema})})
    const built = buildGraphQLSchema(fromJson)
    assert.equal(built.error, undefined)
    assert.ok(built.schema?.getQueryType()?.getFields().user)
    assert.equal(buildGraphQLSchema(fromJson), built, "the same cached copy is built once")

    const fromSdl = buildGraphQLSchema(info({source: "file", sdl: SDL}))
    assert.ok(fromSdl.schema?.getType("RenameInput"))

    assert.match(buildGraphQLSchema(info({introspectionJson: "{\"__schema\": {}}"})).error ?? "", /./)
    assert.match(buildGraphQLSchema(info({sdl: "type Query { a: Missing }"})).error ?? "", /Missing/)
    assert.deepEqual(buildGraphQLSchema(null), {})
})

test("lint reports unknown fields and deprecations at the right place", () => {
    const query = "query { user(id: 1) { name nope } legacy }"
    const diagnostics = lintGraphQL(query, schema)
    const unknown = diagnostics.find((d) => d.message.includes("nope"))
    assert.ok(unknown, JSON.stringify(diagnostics))
    assert.equal(unknown.severity, "error")
    assert.equal(query.slice(unknown.from, unknown.to), "nope")
    const deprecated = diagnostics.find((d) => d.severity === "warning")
    assert.equal(deprecated && query.slice(deprecated.from, deprecated.to), "legacy")
})

test("lint ignores {{variables}} and reports only syntax errors without a schema", () => {
    const withPlaceholders = 'query { user(id: {{userId}}) { name } users(role: {{role}}) { {{field}} } legacyNote: user(id: "{{id}}") { id } }'
    assert.deepEqual(lintGraphQL(withPlaceholders, schema), [])

    assert.deepEqual(lintGraphQL("query { nope }"), [], "no schema: no validation errors")
    const syntax = lintGraphQL("query { user(id: ", null)
    assert.equal(syntax.length, 1)
    assert.match(syntax[0].message, /Syntax Error/)
    assert.ok(syntax[0].to <= "query { user(id: ".length)

    assert.deepEqual(lintGraphQL("", schema), [])
    assert.deepEqual(lintGraphQL("  # just a comment\n", schema), [])
})

test("lint falls back to syntax errors when the schema itself is invalid", () => {
    const invalid = buildSchema("type Query { a: Int } type Query2 implements Missing2 { b: Int } interface Missing2 { c: Int }", {assumeValidSDL: true})
    assert.deepEqual(lintGraphQL("query { nope }", invalid), [])
    assert.equal(lintGraphQL("query {", invalid).length, 1)
})

test("hover shows the field signature and description", () => {
    const query = "query { user(id: {{id}}) { name } }"
    const hover = graphqlHoverText(query, query.indexOf("user") + 1, schema)
    assert.match(hover, /Query\.user/)
    assert.match(hover, /Find a user by id/)
    assert.equal(graphqlHoverText(query, query.indexOf("{{id}}") + 2, schema), "", "no hover inside a placeholder")
    assert.equal(graphqlHoverText(query, 9, null), "")
    assert.equal(graphqlHoverText(query, query.length + 5, schema), "")
})

test("completion suggests fields, also after a placeholder", () => {
    const labels = graphqlCompletions("query { us", 10, schema).map((item) => item.label)
    assert.deepEqual(labels.sort(), ["user", "users"])
    const user = graphqlCompletions("query { us", 10, schema).find((item) => item.label === "user")
    assert.equal(user?.type, "property")
    assert.equal(user?.documentation, "Find a user by id")

    const afterPlaceholder = "query { user(id: {{id}}) { "
    const fields = graphqlCompletions(afterPlaceholder, afterPlaceholder.length, schema).map((item) => item.label)
    assert.ok(fields.includes("name") && fields.includes("role"), fields.join(","))

    const inside = "query { user(id: {{id}}) }"
    assert.deepEqual(graphqlCompletions(inside, inside.indexOf("{{id}}") + 3, schema), [])
})

test("operationName follows edits", () => {
    const one = "query A { a }"
    const two = "query A { a } query B { b }"
    // A second operation appears: choose the first named one.
    assert.equal(operationNameAfterEdit(one, two, ""), "A")
    // The chosen operation still exists: keep it.
    assert.equal(operationNameAfterEdit(two, two, "B"), undefined)
    // The chosen operation was renamed: follow it by position.
    assert.equal(operationNameAfterEdit(two, "query A { a } query C { b }", "B"), "C")
    // Back to one operation: the name is no longer needed.
    assert.equal(operationNameAfterEdit(two, one, "B"), "")
    assert.equal(operationNameAfterEdit(two, one, ""), undefined)
    assert.equal(operationNameAfterEdit(two, one, "A"), undefined)
    // Half-typed: keep whatever is stored.
    assert.equal(operationNameAfterEdit(two, "query A { a } query B {", "B"), undefined)
    // Operations with {{placeholders}} still count.
    assert.equal(operationNameAfterEdit(one, 'query A { a(id: {{x}}) } mutation M { m }', ""), "A")
})

test("schema age reads naturally", () => {
    const now = 1_000_000_000
    assert.equal(describeSchemaAge(now - 20_000, now), "just now")
    assert.equal(describeSchemaAge(now - 5 * 60_000, now), "5 min ago")
    assert.equal(describeSchemaAge(now - 3 * 3_600_000, now), "3 h ago")
    assert.equal(describeSchemaAge(now - 26 * 3_600_000, now), "1 day ago")
    assert.equal(describeSchemaAge(now - 72 * 3_600_000, now), "3 days ago")
    assert.equal(describeSchemaAge(now + 60_000, now), "just now")
})

test("docs model lists roots, types, fields, arguments and values", () => {
    assert.deepEqual(graphqlRootTypes(schema).map((root) => `${root.operation}:${root.name}`), [
        "query:Query", "mutation:Mutation", "subscription:Subscription",
    ])
    assert.equal(graphqlRootTypes(schema)[0].description, "The root query")

    const query = describeGraphQLType(schema, "Query")
    const users = query?.fields.find((field) => field.name === "users")
    assert.equal(users?.type, "[User!]!")
    assert.deepEqual(users?.args.map((arg) => [arg.name, arg.type, arg.defaultValue]), [["first", "Int", "10"], ["role", "Role", undefined]])
    assert.equal(query?.fields.find((field) => field.name === "legacy")?.deprecationReason, "Use user")

    const user = describeGraphQLType(schema, "[User!]!")
    assert.equal(user?.kind, "object")
    assert.deepEqual(user?.interfaces, ["Node"])
    assert.deepEqual(describeGraphQLType(schema, "Node")?.possibleTypes, ["User"])
    assert.equal(describeGraphQLType(schema, "RenameInput")?.fields.find((field) => field.name === "name")?.defaultValue, '"anonymous"')
    assert.deepEqual(describeGraphQLType(schema, "Role")?.enumValues.map((value) => [value.name, value.deprecationReason]), [["ADMIN", undefined], ["USER", "Use ADMIN"]])
    assert.equal(describeGraphQLType(schema, "Nope"), undefined)

    assert.deepEqual(searchGraphQLTypes(schema, "us"), ["User"])
    assert.ok(!searchGraphQLTypes(schema, "").some((name) => name.startsWith("__")))
    assert.equal(namedTypeName("[User!]!"), "User")
})
