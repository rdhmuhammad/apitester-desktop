import assert from "node:assert/strict"
import test from "node:test"
import {formatGraphQLErrorPath, readGraphQLErrors} from "./graphqlResponse.ts"

test("reads errors from parsed JSON and from JSON text", () => {
    const body = {
        data: {user: null},
        errors: [
            {message: "User not found", path: ["user", "friends", 0], locations: [{line: 1, column: 9}], extensions: {code: "NOT_FOUND"}},
            {message: "Second", path: [], locations: [{line: "x"}]},
        ],
    }
    const expected = [
        {message: "User not found", path: ["user", "friends", 0], locations: [{line: 1, column: 9}], extensions: {code: "NOT_FOUND"}},
        {message: "Second"},
    ]
    assert.deepEqual(readGraphQLErrors(body), expected)
    assert.deepEqual(readGraphQLErrors(`  ${JSON.stringify(body)}\n`), expected)
})

test("tolerates odd error entries", () => {
    assert.deepEqual(readGraphQLErrors({errors: ["plain text", {code: 1}, {message: ""}]}), [
        {message: "plain text"},
        {message: "(no message)"},
        {message: "(no message)"},
    ])
})

test("no errors: data only, empty list, not JSON, not GraphQL", () => {
    assert.deepEqual(readGraphQLErrors({data: {me: {id: "1"}}}), [])
    assert.deepEqual(readGraphQLErrors({errors: []}), [])
    assert.deepEqual(readGraphQLErrors("<html>"), [])
    assert.deepEqual(readGraphQLErrors("{not json"), [])
    assert.deepEqual(readGraphQLErrors([{errors: [{message: "x"}]}]), [])
    assert.deepEqual(readGraphQLErrors(null), [])
    assert.deepEqual(readGraphQLErrors({errors: "nope"}), [])
})

test("caps very long error lists", () => {
    const many = {errors: Array.from({length: 500}, (_, i) => ({message: `e${i}`}))}
    assert.equal(readGraphQLErrors(many).length, 200)
})

test("formats paths", () => {
    assert.equal(formatGraphQLErrorPath(["user", "friends", 0, "name"]), "user.friends[0].name")
    assert.equal(formatGraphQLErrorPath([0, "id"]), "[0].id")
    assert.equal(formatGraphQLErrorPath(["user"]), "user")
})
