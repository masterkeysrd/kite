type Status = 'connected' | 'reconnecting' | 'not responding';
type Pending = { resolve: (result: any) => void; reject: (error: Error) => void };

let socket: WebSocket | undefined;
let nextId = 0;
const pending = new Map<number, Pending>();

export function call<T = unknown>(method: string, params: unknown = {}): Promise<T> {
  return new Promise((resolve, reject) => {
    if (socket?.readyState !== WebSocket.OPEN) {
      reject(new Error('Disconnected from Kite'));
      return;
    }
    const id = ++nextId;
    socket.send(JSON.stringify({ id, method, params }));
    pending.set(id, { resolve, reject });
  });
}

export function connect<T>(status: (value: Status) => void, snapshot: (data: T) => void) {
  const url = new URL('kdp', location.href);
  url.protocol = location.protocol === 'https:' ? 'wss:' : 'ws:';
  let retry: number | undefined;

  function disconnect() {
    socket = undefined;
    for (const request of pending.values()) request.reject(new Error('Disconnected from Kite'));
    pending.clear();
  }

  function open() {
    const ws = new WebSocket(url);
    socket = ws;
    ws.onopen = () => {
      if (socket !== ws) return;
      call('Inspector.enable').catch(() => ws.close());
    };
    ws.onmessage = event => {
      if (socket !== ws) return;
      const { id, method, params, result, error } = JSON.parse(event.data);
      if (method === 'Inspector.snapshot') {
        if (params.status === 'not responding') {
          status('not responding');
          return;
        }
        status('connected');
        snapshot(params);
        return;
      }
      const request = pending.get(id);
      if (!request) return;
      pending.delete(id);
      if (error) request.reject(new Error(error.message));
      else request.resolve(result);
    };
    ws.onclose = () => {
      if (socket !== ws) return;
      disconnect();
      status('reconnecting');
      retry = window.setTimeout(open, 1000);
    };
  }

  open();
  return () => {
    window.clearTimeout(retry);
    socket?.close();
    disconnect();
  };
}
