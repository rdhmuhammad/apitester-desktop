import assert from "node:assert/strict"
import test from "node:test"
import {
    analyzeGraphQLOperations,
    isGraphQLSubscription,
    maskGraphQLPlaceholders,
    selectGraphQLOperation,
} from "./graphqlOperations.ts"

test("masks placeholders outside strings with same-length names", () => {
    const query = 'query { user(id: {{userId}}, note: "{{keep}}") { name } } # {{comment}}'
    const masked = maskGraphQLPlaceholders(query)
    assert.equal(masked.length, query.length)
    assert.equal(masked, 'query { user(id: __________, note: "{{keep}}") { name } } # {{comment}}')
    assert.equal(maskGraphQLPlaceholders('"""{{block}}""" {{a}}'), '"""{{block}}""" _____')
})

test("lists named, anonymous and shorthand operations", () => {
    assert.deepEqual(analyzeGraphQLOperations("{ me { id } }"), {operations: [{type: "query"}]})
    assert.deepEqual(
        analyzeGraphQLOperations(`
            query GetUser($id: ID!) { user(id: $id) { ...F } }
            fragment F on User { name }
            mutation Rename { rename(name: "{{name}}") { id } }
            subscription OnUser { userChanged(id: {{userId}}) { name } }
        `),
        {operations: [
            {type: "query", name: "GetUser"},
            {type: "mutation", name: "Rename"},
            {type: "subscription", name: "OnUser"},
        ]},
    )
})

test("falls back to a keyword scan for half-typed documents", () => {
    const analysis = analyzeGraphQLOperations("subscription OnTick { tick(every: 1) { ")
    assert.ok(analysis.syntaxError)
    assert.deepEqual(analysis.operations, [{type: "subscription", name: "OnTick"}])

    const several = analyzeGraphQLOperations(`
        fragment F on Query { a { b } }
        query A { ...F
        subscription B @live { b }
    `)
    // A's braces never close, so B is nested and not seen at the top level.
    assert.deepEqual(several.operations, [{type: "query", name: "A"}])

    assert.deepEqual(analyzeGraphQLOperations("# subscription in a comment\n{ a(").operations, [{type: "query"}])
    assert.deepEqual(analyzeGraphQLOperations('query Q($s: String = "subscription x {") { a(').operations, [{type: "query", name: "Q"}])
    assert.deepEqual(analyzeGraphQLOperations("query Q($o: In = {a: {b: 1}}) @d(x: {y: 2}) { a(").operations, [{type: "query", name: "Q"}])
    assert.deepEqual(analyzeGraphQLOperations("subscription S($o: In = {a: 1}) { s } query { q(").operations, [
        {type: "subscription", name: "S"},
        {type: "query"},
    ])
})

test("selects the operation by name, or the only one", () => {
    const analysis = analyzeGraphQLOperations("query A { a } subscription B { b }")
    assert.equal(selectGraphQLOperation(analysis), undefined)
    assert.deepEqual(selectGraphQLOperation(analysis, "B"), {type: "subscription", name: "B"})
    assert.equal(selectGraphQLOperation(analysis, "Missing"), undefined)
    assert.deepEqual(selectGraphQLOperation(analyzeGraphQLOperations("subscription { tick }")), {type: "subscription"})
})

test("detects subscriptions", () => {
    assert.equal(isGraphQLSubscription("subscription { tick }"), true)
    assert.equal(isGraphQLSubscription("  subscription OnTick { tick(n: {{n}}) }"), true)
    assert.equal(isGraphQLSubscription("query { tick }"), false)
    assert.equal(isGraphQLSubscription(""), false)
    assert.equal(isGraphQLSubscription("query A { a } subscription B { b }"), false)
    assert.equal(isGraphQLSubscription("query A { a } subscription B { b }", "B"), true)
    assert.equal(isGraphQLSubscription("query A { a } subscription B { b }", "A"), false)
})
