import {useAppDispatch, useAppSelector} from "@/app/store/hooks.ts"
import {setResponse, setScriptResult} from "@/app/slices/restApiSlice.ts"
import {selectEditorActiveTabId} from "@/app/slices/editorTabsSlice.ts"
import {useCollection} from "@/layout/hooks/useCollection.ts"
import {useRequestConfig} from "@/pages/editor/hooks/useRequestConfig.ts"
import {
    RequestConfigServices,
    requestConfigQueryKey,
    type RestRequestResponse,
} from "@/pages/editor/services/requestConfig.ts"
import CustomToast from "@/components/common/toast"
import type {SendResponse} from "@/types/response.ts"
import {useQueryClient} from "@tanstack/react-query"
import {isRpcAbortError, rpcErrorMessage} from "@/rpc/client.ts"

const canceledFallbackResponse = (): SendResponse => ({
    rawRequest: "",
    responseTime: 0,
    responseSize: "0",
    responseSizeBytes: 0,
    protocol: "HTTP/1.1",
    statusCode: 0,
    statusText: "Canceled",
    data: null,
    rawText: "",
    contentType: "",
    isBinary: false,
    headers: {},
})

export const useRequestSender = () => {
    const dispatch = useAppDispatch()
    const activeTabId = useAppSelector(selectEditorActiveTabId)
    const {activeCollection} = useCollection()
    const collectionId = activeCollection?.id ?? ""
    const {request} = useRequestConfig(collectionId, activeTabId)
    const queryClient = useQueryClient()

    return async (signal?: AbortSignal) => {
        const currentReq =
            queryClient.getQueryData<RestRequestResponse>(requestConfigQueryKey(collectionId, activeTabId)) ?? request

        if (!currentReq || !request?.id) return

        try {
            const outcome = await RequestConfigServices.executeRequest(
                {collectionId, request: currentReq},
                signal,
            )

            const mutations = outcome.mutations ?? {}
            if (Object.keys(mutations).length > 0) {
                await Promise.all([
                    queryClient.invalidateQueries({queryKey: ["collection", "variables"]}),
                    queryClient.invalidateQueries({queryKey: ["collection", "detail", collectionId]}),
                ])
            }

            if (outcome.canceled) {
                CustomToast.error("Request canceled")
                dispatch(setResponse({requestId: request.id, response: outcome.response ?? canceledFallbackResponse()}))
                return
            }

            if (outcome.preScriptError) {
                CustomToast.error(`Pre-request script error: ${outcome.preScriptError}`)
            } else if (outcome.skipped) {
                outcome.logs.push({
                    type: "info",
                    message: "Request execution skipped by pm.execution.skipRequest()",
                    timestamp: Date.now(),
                    scriptType: "prerequest",
                })
            }

            if (outcome.response) {
                if (outcome.error) {
                    CustomToast.error(outcome.error)
                }
                if (outcome.response.bodyTruncated) {
                    CustomToast.error("Response body is larger than 50 MiB; only the first 50 MiB is shown")
                }
                dispatch(setResponse({requestId: request.id, response: outcome.response}))
            } else if (outcome.error) {
                CustomToast.error(outcome.error)
            }

            if (outcome.postScriptError) {
                CustomToast.error(`Post-request script error: ${outcome.postScriptError}`)
            }

            const results = outcome.results ?? []
            if (results.length > 0 || outcome.logs.length > 0 || Object.keys(mutations).length > 0) {
                dispatch(setScriptResult({
                    requestId: request.id,
                    result: results,
                    mutations,
                    logs: outcome.logs,
                }))
            }
        } catch (err: unknown) {
            if (isRpcAbortError(err)) {
                CustomToast.error("Request canceled")
                dispatch(setResponse({requestId: request.id, response: canceledFallbackResponse()}))
                return
            }
            CustomToast.error(rpcErrorMessage(err, "Request execution failed"))
        }
    }
}
