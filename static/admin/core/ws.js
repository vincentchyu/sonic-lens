export function createWSClient(onEvent) {
    let ws = null;
    let timer = null;
    let closedByUser = false;

    const connect = () => {
        if (closedByUser) return;
        const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
        const url = `${proto}//${window.location.host}/ws`;
        try {
            ws = new WebSocket(url);
        } catch {
            scheduleReconnect();
            return;
        }
        ws.onopen = () => onEvent({ type: '_connected' });
        ws.onmessage = (evt) => {
            try {
                const payload = JSON.parse(evt.data);
                onEvent(payload);
            } catch {
                // 忽略非 JSON 消息
            }
        };
        ws.onclose = () => {
            onEvent({ type: '_disconnected' });
            scheduleReconnect();
        };
        ws.onerror = () => {
            try { ws.close(); } catch { /* noop */ }
        };
    };

    const scheduleReconnect = () => {
        if (closedByUser) return;
        clearTimeout(timer);
        timer = setTimeout(connect, 3500);
    };

    connect();
    return () => {
        closedByUser = true;
        clearTimeout(timer);
        if (ws) ws.close();
    };
}
