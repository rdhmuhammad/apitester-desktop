export type ColtReqMethod = 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'

export interface EditorTab {
  id: string
  label: string
  method: ColtReqMethod | 'TEST' | 'DOC' | 'WS' | 'IO' | 'GQL'
  type: 'request' | 'test' | 'document'
  protocol?: 'websocket' | 'socketio'
  pinned?: boolean
}
