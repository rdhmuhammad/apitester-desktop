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
    /** Set when the body exceeded the runtime's 50 MiB cap and was cut off. */
    bodyTruncated?: boolean;
}

export interface ScriptLog {
    type: "log" | "error" | "warn" | "info"
    message: string
    timestamp: number
    scriptType?: "prerequest" | "postrequest"
}
