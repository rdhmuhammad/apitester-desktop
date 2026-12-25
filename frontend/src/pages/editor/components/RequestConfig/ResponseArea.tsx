import React, {useMemo} from "react"
import {useAppSelector} from "@/app/store/hooks.ts"
import {selectEditorActiveTabId} from "@/app/slices/editorTabsSlice.ts"
import {useCollection} from "@/layout/hooks/useCollection.ts"
import {useRequestConfig} from "@/pages/editor/hooks/useRequestConfig.ts"
import {isSubscriptionRequest, useGraphQLSubscription} from "@/pages/editor/hooks/useGraphQLSubscription.ts"
import ResponseView from "./ResponseView.tsx"
import GraphQLSubscriptionPanel from "./GraphQLSubscriptionPanel.tsx"

/**
 * The response area of an HTTP request tab: the HTTP response, or the live
 * transcript while the request is a GraphQL subscription (or one is open).
 */
const ResponseArea: React.FC = () => {
    const activeTabId = useAppSelector(selectEditorActiveTabId)
    const {activeCollection} = useCollection()
    const collectionId = activeCollection?.id ?? ""
    const {request, activeExampleId} = useRequestConfig(collectionId, activeTabId)
    const subscription = useGraphQLSubscription(collectionId, activeTabId)
    const isSubscription = useMemo(() => isSubscriptionRequest(request), [request])
    const showSubscription = !activeExampleId && (isSubscription || subscription.session.status !== "disconnected")

    if (showSubscription) {
        return <GraphQLSubscriptionPanel session={subscription.session} onClear={subscription.clear}/>
    }
    return <ResponseView/>
}

export default ResponseArea
