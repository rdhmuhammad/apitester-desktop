import {useEffect, useRef} from "react"
import {useQueryClient} from "@tanstack/react-query"
import {useAppDispatch} from "@/app/store/hooks"
import {resetEditorTabs} from "@/app/slices/editorTabsSlice"
import {CollectionServices, onCollectionRefresh} from "@/layout/services/collection"
import {projectListQueryKey, useProject} from "@/layout/hooks/useProject"

export const useCollectionWatch = () => {
    const {activeProject, isLoadingProjects} = useProject()
    const queryClient = useQueryClient()
    const dispatch = useAppDispatch()

    const initializedRef = useRef(false)
    const hasActiveProjectRef = useRef(Boolean(activeProject))

    useEffect(() => {
        hasActiveProjectRef.current = Boolean(activeProject)
    }, [activeProject])

    useEffect(() => {
        if (isLoadingProjects || initializedRef.current) return
        initializedRef.current = true
        if (activeProject) {
            void CollectionServices.startWatch().catch(() => {})
        }
    }, [isLoadingProjects, activeProject])

    useEffect(() => {
        const handlePageHide = () => {
            if (hasActiveProjectRef.current) {
                CollectionServices.stopWatchKeepalive()
            }
        }
        window.addEventListener("pagehide", handlePageHide)
        return () => {
            window.removeEventListener("pagehide", handlePageHide)
        }
    }, [])

    useEffect(() => {
        return onCollectionRefresh((payload) => {
            if (payload.scope !== "list") return
            void queryClient.invalidateQueries({queryKey: ["collection", "list"]})
            void queryClient.refetchQueries({queryKey: ["collection", "list"], type: "active"})
            void queryClient.invalidateQueries({queryKey: projectListQueryKey})
            if (payload.selected_changed) {
                dispatch(resetEditorTabs())
                void queryClient.resetQueries({queryKey: ["collection", "active"]})
                void queryClient.resetQueries({queryKey: ["collection", "tree"]})
            }
        })
    }, [dispatch, queryClient])
}
