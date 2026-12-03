import {useAppSelector} from "@/app/store/hooks.ts";
import {selectEditorActiveTab} from "@/app/slices/editorTabsSlice.ts";
import RequestHeader from "@/layout/components/header/RequestHeader.tsx";
import TestScenarioEditorHeader from "@/layout/components/sidebar/TestScenarioEditorHeader.tsx";
import DocumentEditorHeader from "@/layout/components/header/DocumentEditorHeader.tsx";

const HeaderLayout: React.FC = () => {
    const activeEditorTab = useAppSelector(selectEditorActiveTab)

    return (
        <header className="fixed top-8 z-50 w-full h-[60px] bg-background border-b border-border px-6 shadow-sm
         flex flex-row items-center">
            <div className="w-full">
                <div id="socket-request-header" className={activeEditorTab?.protocol ? "w-full" : "hidden"}/>
                {activeEditorTab?.protocol ? null : activeEditorTab?.type === 'test' ? (
                    <TestScenarioEditorHeader/>
                ) : activeEditorTab?.type === 'document' ? (
                    <DocumentEditorHeader/>
                ) : (
                    <RequestHeader />
                )}
            </div>
        </header>
    )
}

export default HeaderLayout
