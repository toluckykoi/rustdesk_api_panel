import * as message from "./message.js";
import * as rendezvous from "./rendezvous.js";
import * as globals from "./globals";

type Keys = "message" | "open" | "close" | "error";

// 等待队列项：收到下一条消息或连接状态变化时唤醒
type Waiter = {
  resolve: (v: rendezvous.RendezvousMessage | message.Message) => void;
  reject: (e: any) => void;
  timer: any;
};

export default class Websock {
  _websocket: WebSocket;
  _eventHandlers: { [key in Keys]: Function };
  _buf: (rendezvous.RendezvousMessage | message.Message)[];
  _waiters: Waiter[];
  _status: any;
  _latency: number;
  _secretKey: [Uint8Array, number, number] | undefined;
  _uri: string;
  _isRendezvous: boolean;
  _closed: boolean;

  constructor(uri: string, isRendezvous: boolean = true) {
    this._eventHandlers = {
      message: (_: any) => {},
      open: () => {},
      close: () => {},
      error: () => {},
    };
    this._uri = uri;
    this._status = "";
    this._buf = [];
    this._waiters = [];
    this._closed = false;
    this._websocket = new WebSocket(uri);
    this._websocket.onmessage = this._recv_message.bind(this);
    this._websocket.binaryType = "arraybuffer";
    this._latency = new Date().getTime();
    this._isRendezvous = isRendezvous;
  }

  latency(): number {
    return this._latency;
  }

  // 已排队待发送的字节数: 用于文件传输等大流量场景做背压
  bufferedAmount(): number {
    return this._websocket ? this._websocket.bufferedAmount : 0;
  }

  setSecretKey(key: Uint8Array) {
    this._secretKey = [key, 0, 0];
  }

  sendMessage(json: message.DeepPartial<message.Message>) {
    let data = message.Message.encode(
      message.Message.fromPartial(json)
    ).finish();
    let k = this._secretKey;
    if (k) {
      k[1] += 1;
      data = globals.encrypt(data, k[1], k[0]);
    }
    this._websocket.send(data);
  }

  sendRendezvous(data: rendezvous.DeepPartial<rendezvous.RendezvousMessage>) {
    this._websocket.send(
      rendezvous.RendezvousMessage.encode(
        rendezvous.RendezvousMessage.fromPartial(data)
      ).finish()
    );
  }

  parseMessage(data: Uint8Array) {
    return message.Message.decode(data);
  }

  parseRendezvous(data: Uint8Array) {
    return rendezvous.RendezvousMessage.decode(data);
  }

  // Event Handlers
  off(evt: Keys) {
    this._eventHandlers[evt] = () => {};
  }

  on(evt: Keys, handler: Function) {
    this._eventHandlers[evt] = handler;
  }

  async open(timeout: number = 12000): Promise<Websock> {
    return new Promise((resolve, reject) => {
      let settled = false;
      const timer = setTimeout(() => {
        if (!settled) {
          settled = true;
          reject(this._status || "Timeout");
        }
      }, timeout);
      this._websocket.onopen = () => {
        if (settled) return;
        settled = true;
        clearTimeout(timer);
        this._latency = new Date().getTime() - this._latency;
        this._status = "open";
        console.debug(">> WebSock.onopen");
        if (this._websocket?.protocol) {
          console.info(
            "Server choose sub-protocol: " + this._websocket.protocol
          );
        }

        this._eventHandlers.open();
        console.info("WebSock.onopen");
        resolve(this);
      };
      this._websocket.onclose = (e) => {
        this._status = e;
        this._flushWaiters();
        console.error("WebSock.onclose: ");
        console.error(e);
        this._eventHandlers.close(e);
        if (!settled) {
          settled = true;
          clearTimeout(timer);
          reject("Reset by the peer");
        }
      };
      this._websocket.onerror = (e: any) => {
        if (!this._status) {
          if (!settled) {
            settled = true;
            clearTimeout(timer);
            reject(
              "Failed to connect to " +
                (this._isRendezvous ? "rendezvous" : "relay") +
                " server"
            );
          }
          return;
        }
        this._status = e;
        this._flushWaiters();
        console.error("WebSock.onerror: ");
        console.error(e);
        this._eventHandlers.error(e);
      };
    });
  }

  // 事件驱动取消息：有缓存立即返回，否则挂起等待，避免 1ms 轮询空转
  async next(
    timeout = 12000
  ): Promise<rendezvous.RendezvousMessage | message.Message> {
    if (this._buf.length) {
      return this._buf.shift()!;
    }
    if (this._status != "open") {
      return Promise.reject(this._status);
    }
    return new Promise((resolve, reject) => {
      const waiter: Waiter = {
        resolve,
        reject,
        timer: setTimeout(() => {
          const i = this._waiters.indexOf(waiter);
          if (i >= 0) this._waiters.splice(i, 1);
          reject("Timeout");
        }, timeout),
      };
      this._waiters.push(waiter);
    });
  }

  // 有新消息/状态变化时唤醒等待者：有消息先满足，连接已断则拒绝，否则继续等待
  _flushWaiters() {
    if (!this._waiters.length) return;
    const connected = this._status === "open";
    const remain: Waiter[] = [];
    for (const w of this._waiters) {
      if (this._buf.length) {
        clearTimeout(w.timer);
        w.resolve(this._buf.shift()!);
      } else if (!connected) {
        clearTimeout(w.timer);
        w.reject(this._status);
      } else {
        remain.push(w);
      }
    }
    this._waiters = remain;
  }

  close() {
    this._status = "";
    this._closed = true;
    this._flushWaiters();
    if (this._websocket) {
      if (
        this._websocket.readyState === WebSocket.OPEN ||
        this._websocket.readyState === WebSocket.CONNECTING
      ) {
        console.info("Closing WebSocket connection");
        this._websocket.close();
      }

      this._websocket.onmessage = () => {};
    }
  }

  _recv_message(e: any) {
    if (e.data instanceof window.ArrayBuffer) {
      let bytes = new Uint8Array(e.data);
      const k = this._secretKey;
      if (k) {
        k[2] += 1;
        bytes = globals.decrypt(bytes, k[2], k[0]);
      }
      this._buf.push(
        this._isRendezvous
          ? this.parseRendezvous(bytes)
          : this.parseMessage(bytes)
      );
      this._flushWaiters();
    }
    this._eventHandlers.message(e.data);
  }
}
