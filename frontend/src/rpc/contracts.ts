import type {
    CreateCollectionRequest,
    CreateCollectionResponse,
    CreateVariableRequest,
    CreateVariableResponse,
    DeleteCollectionRequest,
    DeleteCollectionResponse,
    DeleteVariableRequest,
    DeleteVariableResponse,
    GetActiveCollectionRequest,
    GetActiveCollectionResponse,
    GetCollectionAuthRequest,
    GetCollectionAuthResponse,
    GetPreScriptRequest,
    GetPreScriptResponse,
    GetVariablesRequest,
    GetVariablesResponse,
    ListCollectionsRequest,
    ListCollectionsResponse,
    ResolveVariableRequest,
    ResolveVariableResponse,
    SearchVariablesRequest,
    SearchVariablesResponse,
    SelectBaseURLRequest,
    SelectBaseURLResponse,
    SelectCollectionRequest,
    SelectCollectionResponse,
    StartWatchingRequest,
    StartWatchingResponse,
    StopWatchingRequest,
    StopWatchingResponse,
    UpdateCollectionAuthRequest,
    UpdateCollectionAuthResponse,
    UpdateCollectionRequest,
    UpdateCollectionResponse,
    UpdatePreScriptRequest,
    UpdatePreScriptResponse,
    UpdateVariableRequest,
    UpdateVariableResponse,
    WatchCollectionRefreshRequest,
    WatchCollectionRefreshResponse,
} from "../../electron/rpc/gen/apitester/v1/collection.js"
import type {
    CreateDocumentFolderRequest,
    CreateDocumentFolderResponse,
    CreateDocumentRequest,
    CreateDocumentResponse,
    DeleteDocumentItemRequest,
    DeleteDocumentItemResponse,
    EditDocumentContentRequest,
    EditDocumentContentResponse,
    GetDocumentContentRequest,
    GetDocumentContentResponse,
    GetDocumentTreeRequest,
    GetDocumentTreeResponse,
    MoveDocumentRequest,
    MoveDocumentResponse,
    RenameDocumentRequest,
    RenameDocumentResponse,
    WatchDocumentationRefreshRequest,
    WatchDocumentationRefreshResponse,
} from "../../electron/rpc/gen/apitester/v1/documentation.js"
import type {
    ReadEnvironmentsRequest,
    ReadEnvironmentsResponse,
    WriteEnvironmentsRequest,
    WriteEnvironmentsResponse,
} from "../../electron/rpc/gen/apitester/v1/environment.js"
import type {
    DeleteProjectRequest,
    DeleteProjectResponse,
    ListProjectsRequest,
    ListProjectsResponse,
    OpenProjectRequest,
    OpenProjectResponse,
    SelectProjectRequest,
    SelectProjectResponse,
    UpdateProjectRequest,
    UpdateProjectResponse,
} from "../../electron/rpc/gen/apitester/v1/project.js"
import type {
    CreateRestFolderRequest,
    CreateRestFolderResponse,
    CreateRestRequestRequest,
    CreateRestRequestResponse,
    DeleteRestRequestRequest,
    DeleteRestRequestResponse,
    EditPathVariableRequest,
    EditPathVariableResponse,
    GetMockDataRequest,
    GetMockDataResponse,
    GetRestRequestRequest,
    GetRestRequestResponse,
    RenameTreeItemRequest,
    RenameTreeItemResponse,
    SavePostRequestScriptRequest,
    SavePostRequestScriptResponse,
    SaveResponseRequest,
    SaveResponseResponse,
    UpdateFormDataBodyRequest,
    UpdateFormDataBodyResponse,
    UpdateGraphQLBodyRequest,
    UpdateGraphQLBodyResponse,
    UpdateHeadersRequest,
    UpdateHeadersResponse,
    UpdateJSONBodyRequest,
    UpdateJSONBodyResponse,
    UpdateMethodRequest,
    UpdateMethodResponse,
    UpdateNameRequest,
    UpdateNameResponse,
    UpdatePostRequestScriptRequest,
    UpdatePostRequestScriptResponse,
    UpdateQueryRequest,
    UpdateQueryResponse,
    UpdateRequestAuthRequest,
    UpdateRequestAuthResponse,
    UpdateRequestTreeRequest,
    UpdateRequestTreeResponse,
    UpdateSocketRequestRequest,
    UpdateSocketRequestResponse,
    UpdateURLRequest,
    UpdateURLResponse,
} from "../../electron/rpc/gen/apitester/v1/restrequest.js"
import type {
    ExecuteRequest,
    ExecuteResponse,
    ClearGraphQLSchemaRequest,
    ClearGraphQLSchemaResponse,
    GetGraphQLSchemaRequest,
    GetGraphQLSchemaResponse,
    ImportGraphQLSchemaRequest,
    ImportGraphQLSchemaResponse,
    IntrospectGraphQLRequest,
    IntrospectGraphQLResponse,
    ResolveRequestRequest,
    ResolveRequestResponse,
    RunPreScriptRequest,
    RunPreScriptResponse,
} from "../../electron/rpc/gen/apitester/v1/runtime.js"
import type {
    DeleteTestRequest,
    DeleteTestResponse,
    ListTestsRequest,
    ListTestsResponse,
    ReadTestRequest,
    ReadTestResponse,
    WriteTestRequest,
    WriteTestResponse,
} from "../../electron/rpc/gen/apitester/v1/testsuits.js"
import type {
    GetRequestTreeRequest,
    GetRequestTreeResponse,
    GetTestSuiteTreeRequest,
    GetTestSuiteTreeResponse,
} from "../../electron/rpc/gen/apitester/v1/tree.js"

type UnaryContract<Req, Res> = {req: Req; res: Res; stream: false}
type StreamContract<Req, Res> = {req: Req; res: Res; stream: true}

export interface RpcContracts {
    ProjectService: {
        listProjects: UnaryContract<ListProjectsRequest, ListProjectsResponse>
        openProject: UnaryContract<OpenProjectRequest, OpenProjectResponse>
        selectProject: UnaryContract<SelectProjectRequest, SelectProjectResponse>
        updateProject: UnaryContract<UpdateProjectRequest, UpdateProjectResponse>
        deleteProject: UnaryContract<DeleteProjectRequest, DeleteProjectResponse>
    }
    EnvironmentService: {
        readEnvironments: UnaryContract<ReadEnvironmentsRequest, ReadEnvironmentsResponse>
        writeEnvironments: UnaryContract<WriteEnvironmentsRequest, WriteEnvironmentsResponse>
    }
    TestSuiteService: {
        listTests: UnaryContract<ListTestsRequest, ListTestsResponse>
        readTest: UnaryContract<ReadTestRequest, ReadTestResponse>
        writeTest: UnaryContract<WriteTestRequest, WriteTestResponse>
        deleteTest: UnaryContract<DeleteTestRequest, DeleteTestResponse>
    }
    TreeService: {
        getRequestTree: UnaryContract<GetRequestTreeRequest, GetRequestTreeResponse>
        getTestSuiteTree: UnaryContract<GetTestSuiteTreeRequest, GetTestSuiteTreeResponse>
    }
    RuntimeService: {
        execute: UnaryContract<ExecuteRequest, ExecuteResponse>
        runPreScript: UnaryContract<RunPreScriptRequest, RunPreScriptResponse>
        resolveRequest: UnaryContract<ResolveRequestRequest, ResolveRequestResponse>
        introspectGraphQl: UnaryContract<IntrospectGraphQLRequest, IntrospectGraphQLResponse>
        getGraphQlSchema: UnaryContract<GetGraphQLSchemaRequest, GetGraphQLSchemaResponse>
        importGraphQlSchema: UnaryContract<ImportGraphQLSchemaRequest, ImportGraphQLSchemaResponse>
        clearGraphQlSchema: UnaryContract<ClearGraphQLSchemaRequest, ClearGraphQLSchemaResponse>
    }
    CollectionService: {
        listCollections: UnaryContract<ListCollectionsRequest, ListCollectionsResponse>
        startWatching: UnaryContract<StartWatchingRequest, StartWatchingResponse>
        stopWatching: UnaryContract<StopWatchingRequest, StopWatchingResponse>
        getVariables: UnaryContract<GetVariablesRequest, GetVariablesResponse>
        searchVariables: UnaryContract<SearchVariablesRequest, SearchVariablesResponse>
        resolveVariable: UnaryContract<ResolveVariableRequest, ResolveVariableResponse>
        getPreScript: UnaryContract<GetPreScriptRequest, GetPreScriptResponse>
        updatePreScript: UnaryContract<UpdatePreScriptRequest, UpdatePreScriptResponse>
        getCollectionAuth: UnaryContract<GetCollectionAuthRequest, GetCollectionAuthResponse>
        updateCollectionAuth: UnaryContract<UpdateCollectionAuthRequest, UpdateCollectionAuthResponse>
        createCollection: UnaryContract<CreateCollectionRequest, CreateCollectionResponse>
        updateCollection: UnaryContract<UpdateCollectionRequest, UpdateCollectionResponse>
        deleteCollection: UnaryContract<DeleteCollectionRequest, DeleteCollectionResponse>
        selectCollection: UnaryContract<SelectCollectionRequest, SelectCollectionResponse>
        getActiveCollection: UnaryContract<GetActiveCollectionRequest, GetActiveCollectionResponse>
        createVariable: UnaryContract<CreateVariableRequest, CreateVariableResponse>
        updateVariable: UnaryContract<UpdateVariableRequest, UpdateVariableResponse>
        deleteVariable: UnaryContract<DeleteVariableRequest, DeleteVariableResponse>
        selectBaseUrl: UnaryContract<SelectBaseURLRequest, SelectBaseURLResponse>
        watchCollectionRefresh: StreamContract<WatchCollectionRefreshRequest, WatchCollectionRefreshResponse>
    }
    RestRequestService: {
        getMockData: UnaryContract<GetMockDataRequest, GetMockDataResponse>
        createRestRequest: UnaryContract<CreateRestRequestRequest, CreateRestRequestResponse>
        createRestFolder: UnaryContract<CreateRestFolderRequest, CreateRestFolderResponse>
        renameTreeItem: UnaryContract<RenameTreeItemRequest, RenameTreeItemResponse>
        getRestRequest: UnaryContract<GetRestRequestRequest, GetRestRequestResponse>
        updateSocketRequest: UnaryContract<UpdateSocketRequestRequest, UpdateSocketRequestResponse>
        deleteRestRequest: UnaryContract<DeleteRestRequestRequest, DeleteRestRequestResponse>
        updateRequestTree: UnaryContract<UpdateRequestTreeRequest, UpdateRequestTreeResponse>
        updateMethod: UnaryContract<UpdateMethodRequest, UpdateMethodResponse>
        updateName: UnaryContract<UpdateNameRequest, UpdateNameResponse>
        updateUrl: UnaryContract<UpdateURLRequest, UpdateURLResponse>
        editPathVariable: UnaryContract<EditPathVariableRequest, EditPathVariableResponse>
        updateHeaders: UnaryContract<UpdateHeadersRequest, UpdateHeadersResponse>
        updateRequestAuth: UnaryContract<UpdateRequestAuthRequest, UpdateRequestAuthResponse>
        updateQuery: UnaryContract<UpdateQueryRequest, UpdateQueryResponse>
        updateJsonBody: UnaryContract<UpdateJSONBodyRequest, UpdateJSONBodyResponse>
        updateFormDataBody: UnaryContract<UpdateFormDataBodyRequest, UpdateFormDataBodyResponse>
        updateGraphQlBody: UnaryContract<UpdateGraphQLBodyRequest, UpdateGraphQLBodyResponse>
        updatePostRequestScript: UnaryContract<UpdatePostRequestScriptRequest, UpdatePostRequestScriptResponse>
        saveResponse: UnaryContract<SaveResponseRequest, SaveResponseResponse>
        savePostRequestScript: UnaryContract<SavePostRequestScriptRequest, SavePostRequestScriptResponse>
    }
    DocumentationService: {
        getDocumentTree: UnaryContract<GetDocumentTreeRequest, GetDocumentTreeResponse>
        getDocumentContent: UnaryContract<GetDocumentContentRequest, GetDocumentContentResponse>
        createDocument: UnaryContract<CreateDocumentRequest, CreateDocumentResponse>
        createDocumentFolder: UnaryContract<CreateDocumentFolderRequest, CreateDocumentFolderResponse>
        renameDocument: UnaryContract<RenameDocumentRequest, RenameDocumentResponse>
        moveDocument: UnaryContract<MoveDocumentRequest, MoveDocumentResponse>
        deleteDocumentItem: UnaryContract<DeleteDocumentItemRequest, DeleteDocumentItemResponse>
        editDocumentContent: UnaryContract<EditDocumentContentRequest, EditDocumentContentResponse>
        watchDocumentationRefresh: StreamContract<WatchDocumentationRefreshRequest, WatchDocumentationRefreshResponse>
    }
}
