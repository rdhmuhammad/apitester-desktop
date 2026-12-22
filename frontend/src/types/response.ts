export interface SendResponse {
    rawRequest: string;
    responseTime: number;
    responseSize: string;
    responseSizeBytes?: number;
    protocol: string;
    statusCode: number;
    statusText: string;
    data: unknown;
    rawText?: string;
    contentType?: string;
    isBinary?: boolean;
    headers?: Record<string, string>;
}

export interface ScriptLog {
    type: "log" | "error" | "warn" | "info"
    message: string
    timestamp: number
    scriptType?: "prerequest" | "postrequest"
}
