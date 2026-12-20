import Websock from "./websock";
import * as message from "./message.js";
import * as rendezvous from "./rendezvous.js";
import { loadVp9 } from "./codec";
import * as sha256 from "fast-sha256";
import * as globals from "./globals";
import { decompress, mapKey, sleep } from "./common";
import {
  sessionGet,
  sessionSet,
  isAuthorizedPeer,
  isLoggedIn,
  getSharePeerId,
} from "./ljw";

const PORT = 21116;
// only the first is used to init `HOST`
const HOSTS = [
  "rs-sg.rustdesk.com",
  "rs-cn.rustdesk.com",
  "rs-us.rustdesk.com",
];
let HOST = sessionGet("rendezvous-server") || HOSTS[0];
//根据协议设置为ws或wss
const SCHEMA = location.protocol == "https:" ? "wss://" : "ws://";

type MsgboxCallback = (type: string, title: string, text: string) => void;
type DrawCallback = (data: Uint8Array) => void;

// 单个文件传输任务
type UploadFile = {
  name: string;
  data: Uint8Array;
  lastModified: number;
};
type FileJob = {
  id: number;
  isUpload: boolean;
  remotePath: string;
  entries: message.FileEntry[];
  // 下载: 已收到的分块
  files: { [fileNum: number]: { chunks: Uint8Array[]; size: number; received: number } };
  // 上传: 待发送的数据
  uploads: UploadFile[];
  lastProgress: number;
  // 上传状态机
  curFile: number;
  sending: boolean;
  confirmed: boolean;
  blkId: number;
  sentBytes: number;
};

const BLOCK_SIZE = 128 * 1024;

// Dart 侧布尔参数有 bool 与 "true"/"false" 字符串两种形态
function toBool(v: any): boolean {
  return v === true || v === "true" || v === 1 || v === "1";
}

// 远端路径拼接: 按目标目录已有分隔符风格拼接
function joinRemotePath(dir: string, name: string): string {
  if (!dir) return name;
  const sep = dir.indexOf("\\") >= 0 && dir.indexOf("/") < 0 ? "\\" : "/";
  return dir.replace(/[\\/]+$/, "") + sep + name;
}


export default class Connection {
  _ws: Websock | undefined;
  _id: string;
  _hash: message.Hash | undefined;
  _msgbox: MsgboxCallback;
  _draw: DrawCallback;
  _peerInfo: message.PeerInfo | undefined;
  _firstFrame: Boolean | undefined;
  _videoDecoder: any;
  _password: Uint8Array | undefined;
  _options: any;
  _videoTestSpeed: number[];
  // 解码流水线: 只保留最新一帧, 避免解码积压导致延迟累积
  _videoQueue: message.VideoFrame[];
  _decoding: boolean;
  // 文件传输任务表
  _fileJobs: { [id: number]: FileJob };
  // 是否为文件传输连接(Dart 的 connect_file_transfer)
  _isFileTransfer: boolean;
  // 远端当前目录(用于页面内上传按钮定位目标目录)
  _remoteDir: string;

  constructor() {
    this._msgbox = globals.msgbox;
    this._draw = globals.draw;
    this._id = "";
    this._videoTestSpeed = [0, 0];
    this._videoQueue = [];
    this._decoding = false;
    this._fileJobs = {};
    this._isFileTransfer = false;
    this._remoteDir = "";
  }

  async start(id: string, isFileTransfer: boolean = false) {
    // 未登录且不是当前标签页分享授权的设备, 不允许建立连接
    if (!isAuthorizedPeer(id)) {
      // Dart 会话页在 setByName("connect") 之后才注册 onGlobalEvent,
      // 延后一个事件循环再弹窗, 否则回调尚未就绪
      setTimeout(() => this.msgbox("error", "Login Required", "请先登录后使用 / Please login first"), 0);
      return;
    }
    this._isFileTransfer = !!isFileTransfer;
    try {
      await this._start(id);
    } catch (e: any) {
      this.msgbox(
        "error",
        "Connection Error",
        e && e.type == "close" ? "Reset by the peer" : String(e)
      );
      globals.updateClient(this._id || id, { authorized: false });
    }
  }

  async _start(id: string) {
    if (!this._options) {
      // 直接引用缓存中的 peer 对象, setOption 原地修改后能被 savePeer 持久化
      const peers = globals.getPeers() as any;
      if (!peers[id]) peers[id] = {};
      this._options = peers[id];
    }
    if (!this._password) {
      const p = this.getOption("password");
      if (p) {
        try {
          this._password = Uint8Array.from(JSON.parse("[" + p + "]"));
        } catch (e) {
          console.error(e);
        }
      }
    }
    this.loadVideoDecoder();
    const uri = getDefaultUri();
    const ws = new Websock(uri, true);
    this._ws = ws;
    this._id = id;
    // 注册到 Dart 侧依赖的客户端状态表(clients_state / connect_statue)
    globals.registerClient(id, {
      peer_id: id,
      is_file_transfer: this._isFileTransfer,
      authorized: false,
    });
    console.log(
      new Date() + ": Conntecting to rendezvoous server: " + uri + ", for " + id
    );
    await ws.open();
    console.log(new Date() + ": Connected to rendezvoous server");
    const conn_type = this._isFileTransfer
      ? rendezvous.ConnType.FILE_TRANSFER
      : rendezvous.ConnType.DEFAULT_CONN;
    const nat_type = rendezvous.NatType.SYMMETRIC;
    const punch_hole_request = rendezvous.PunchHoleRequest.fromPartial({
      id,
      licence_key: sessionGet("key") || undefined,
      conn_type,
      nat_type,
      token: sessionGet("access_token") || undefined,
    });
    ws.sendRendezvous({ punch_hole_request });
    const msg = (await ws.next()) as rendezvous.RendezvousMessage;
    ws.close();
    console.log(new Date() + ": Got relay response", msg);
    const phr = msg.punch_hole_response;
    const rr = msg.relay_response;
    if (phr) {
      if (phr?.other_failure) {
        this.msgbox("error", "Error", phr?.other_failure);
        return;
      }
      if (phr.failure != rendezvous.PunchHoleResponse_Failure.UNRECOGNIZED) {
        switch (phr?.failure) {
          case rendezvous.PunchHoleResponse_Failure.ID_NOT_EXIST:
            this.msgbox("error", "Error", "ID does not exist");
            break;
          case rendezvous.PunchHoleResponse_Failure.OFFLINE:
            this.msgbox("error", "Error", "Remote desktop is offline");
            break;
          case rendezvous.PunchHoleResponse_Failure.LICENSE_MISMATCH:
            this.msgbox("error", "Error", "Key mismatch");
            break;
          case rendezvous.PunchHoleResponse_Failure.LICENSE_OVERUSE:
            this.msgbox("error", "Error", "Key overuse");
            break;
        }
      }
    } else if (rr) {
      if (!rr.version) {
        this.msgbox("error", "Error", "Remote version is low, not support web");
        return;
      }
      await this.connectRelay(rr);
    }
  }

  async connectRelay(rr: rendezvous.RelayResponse) {
    const pk = rr.pk;
    let uri = rr.relay_server;
    if (uri) {
      uri = getrUriFromRs(uri, true, 2);
    } else {
      uri = getDefaultUri(true);
    }
    const uuid = rr.uuid;
    console.log(new Date() + ": Connecting to relay server: " + uri);
    const ws = new Websock(uri, false);
    await ws.open();
    console.log(new Date() + ": Connected to relay server");
    this._ws = ws;
    const request_relay = rendezvous.RequestRelay.fromPartial({
      licence_key: sessionGet("key") || undefined,
      uuid,
    });
    ws.sendRendezvous({ request_relay });
    const secure = (await this.secure(pk)) || false;
    globals.pushEvent("connection_ready", { secure, direct: false });
    await this.msgLoop();
  }

  async secure(pk: Uint8Array | undefined) {
    if (pk) {
      const RS_PK = "OeVuKk5nlHiXp+APNn0Y3pC1Iwpwn44JGqrQCsWqmBw=";
      try {
        pk = await globals.verify(pk, sessionGet("key") || RS_PK);
        if (pk) {
          const idpk = message.IdPk.decode(pk);
          if (idpk.id == this._id) {
            pk = idpk.pk;
          }
        }
        if (pk?.length != 32) {
          pk = undefined;
        }
      } catch (e) {
        console.error(e);
        pk = undefined;
      }
      if (!pk)
        console.error(
          "Handshake failed: invalid public key from rendezvous server"
        );
    }
    if (!pk) {
      // send an empty message out in case server is setting up secure and waiting for first message
      const public_key = message.PublicKey.fromPartial({});
      this._ws?.sendMessage({ public_key });
      return;
    }
    const msg = (await this._ws?.next()) as message.Message;
    let signedId: any = msg?.signed_id;
    if (!signedId) {
      console.error("Handshake failed: invalid message type");
      const public_key = message.PublicKey.fromPartial({});
      this._ws?.sendMessage({ public_key });
      return;
    }
    try {
      signedId = await globals.verify(signedId.id, Uint8Array.from(pk!));
    } catch (e) {
      console.error(e);
      // fall back to non-secure connection in case pk mismatch
      console.error("pk mismatch, fall back to non-secure");
      const public_key = message.PublicKey.fromPartial({});
      this._ws?.sendMessage({ public_key });
      return;
    }
    const idpk = message.IdPk.decode(signedId);
    const id = idpk.id;
    const theirPk = idpk.pk;
    if (id != this._id!) {
      console.error("Handshake failed: sign failure");
      const public_key = message.PublicKey.fromPartial({});
      this._ws?.sendMessage({ public_key });
      return;
    }
    if (theirPk.length != 32) {
      console.error(
        "Handshake failed: invalid public box key length from peer"
      );
      const public_key = message.PublicKey.fromPartial({});
      this._ws?.sendMessage({ public_key });
      return;
    }
    const [mySk, asymmetric_value] = globals.genBoxKeyPair();
    const secret_key = globals.genSecretKey();
    const symmetric_value = globals.seal(secret_key, theirPk, mySk);
    const public_key = message.PublicKey.fromPartial({
      asymmetric_value,
      symmetric_value,
    });
    this._ws?.sendMessage({ public_key });
    this._ws?.setSecretKey(secret_key);
    console.log("secured");
    return true;
  }

  async msgLoop() {
    while (true) {
      if (!this._ws) return;
      let msg: message.Message;
      try {
        msg = (await this._ws?.next()) as message.Message;
      } catch (e) {
        // 连接已断开, 退出循环
        console.info("msgLoop exit:", e);
        return;
      }
      // console.log("msg", msg);
      if (msg?.hash) {
        this._hash = msg?.hash;
        const tmp = this.getOption("tmppwd");
        if (!this._password && tmp) {
          this._password = Uint8Array.from(JSON.parse("[" + tmp + "]"));
          this.setOption("tmppwd", "");
        }
        if (!this._password)
          this.msgbox("input-password", "Password Required", "");
        this.login();
      } else if (msg?.test_delay) {
        const test_delay = msg?.test_delay;
        console.log(test_delay);
        if (!test_delay.from_client) {
          this._ws?.sendMessage({ test_delay });
        }
      } else if (msg?.login_response) {
        const r = msg?.login_response;
        if (r.error) {
          globals.updateClient(this._id, { authorized: false });
          if (r.error == "Wrong Password") {
            this._password = undefined;
            this.msgbox(
              "re-input-password",
              r.error,
              "Do you want to enter again?"
            );
          } else {
            this.msgbox("error", "Login Error", r.error);
          }
        } else if (r.peer_info) {
          this.handlePeerInfo(r.peer_info);
        }
      } else if (msg?.video_frame) {
        this.handleVideoFrame(msg?.video_frame!);
      } else if (msg?.clipboard) {
        const cb = msg?.clipboard;
        if (cb.compress) {
          const c = await decompress(cb.content);
          if (!c) continue;
          cb.content = c;
        }
        try {
          globals.copyToClipboard(new TextDecoder().decode(cb.content));
        } catch (e) {
          console.error(e);
        }
      } else if (msg?.cursor_data) {
        const cd = msg?.cursor_data;
        const c = await decompress(cd.colors);
        if (!c) continue;
        cd.colors = c;
        globals.pushEvent("cursor_data", cd);
      } else if (msg?.cursor_id) {
        globals.pushEvent("cursor_id", { id: msg?.cursor_id });
      } else if (msg?.cursor_position) {
        globals.pushEvent("cursor_position", msg?.cursor_position);
      } else if (msg?.file_response) {
        await this.handleFileResponse(msg.file_response);
      } else if (msg?.file_action) {
        this.handleFileAction(msg.file_action);
      } else if (msg?.misc) {
        if (!this.handleMisc(msg?.misc)) break;
      } else if (msg?.audio_frame) {
        globals.playAudio(msg?.audio_frame.data);
      }
    }
  }

  msgbox(type_: string, title: string, text: string) {
    this._msgbox?.(type_, title, text);
  }

  draw(frame: any) {
    // 只调用一次绘制回调: 默认回调即 globals.draw, 此处再调一次会导致每帧重复渲染
    this._draw?.(frame);
  }

  close() {
    this._videoQueue = [];
    this._ws?.close();
    this._ws = undefined;
    this._videoDecoder?.close();
    this._videoDecoder = undefined;
    this._fileJobs = {};
    if (this._id) globals.removeClient(this._id);
    globals.hideUploadButton?.();
  }

  refresh() {
    const misc = message.Misc.fromPartial({ refresh_video: true });
    this._ws?.sendMessage({ misc });
  }

  setMsgbox(callback: MsgboxCallback) {
    this._msgbox = callback;
  }

  setDraw(callback: DrawCallback) {
    this._draw = callback;
  }

  login(password: string | undefined = undefined) {
    if (password) {
      const salt = this._hash?.salt;
      let p = hash([password, salt!]);
      this._password = p;
      const challenge = this._hash?.challenge;
      p = hash([p, challenge!]);
      this.msgbox("connecting", "Connecting...", "Logging in...");
      this._sendLoginMessage(p);
    } else {
      let p = this._password;
      if (p) {
        const challenge = this._hash?.challenge;
        p = hash([p, challenge!]);
      }
      this._sendLoginMessage(p);
    }
  }

  async reconnect() {
    const isFt = this._isFileTransfer;
    this.close();
    await this.start(this._id, isFt);
  }

  _sendLoginMessage(password: Uint8Array | undefined = undefined) {
    const login_request = message.LoginRequest.fromPartial({
      username: this._id!,
      my_id: "web", // to-do
      my_name: "web", // to-do
      password,
      option: this.getOptionMessage(),
      file_transfer: this._isFileTransfer
        ? message.FileTransfer.fromPartial({
            dir: this._remoteDir || "",
            show_hidden: true,
          })
        : undefined,
      video_ack_required: !this._isFileTransfer,
    });
    this._ws?.sendMessage({ login_request });
  }

  getOptionMessage(): message.OptionMessage | undefined {
    let n = 0;
    const msg = message.OptionMessage.fromPartial({});
    const q = this.getImageQualityEnum(this.getImageQuality(), true);
    const yes = message.OptionMessage_BoolOption.Yes;
    if (q != undefined) {
      msg.image_quality = q;
      n += 1;
    }
    if (this._options["show-remote-cursor"]) {
      msg.show_remote_cursor = yes;
      n += 1;
    }
    if (this._options["lock-after-session-end"]) {
      msg.lock_after_session_end = yes;
      n += 1;
    }
    if (this._options["privacy-mode"]) {
      msg.privacy_mode = yes;
      n += 1;
    }
    if (this._options["disable-audio"]) {
      msg.disable_audio = yes;
      n += 1;
    }
    if (this._options["disable-clipboard"]) {
      msg.disable_clipboard = yes;
      n += 1;
    }
    return n > 0 ? msg : undefined;
  }

  sendVideoReceived() {
    const misc = message.Misc.fromPartial({ video_received: true });
    this._ws?.sendMessage({ misc });
  }

  // 视频帧入队: 解码跟不上时丢弃旧帧, 只保留最新一帧, 避免延迟累积
  handleVideoFrame(vf: message.VideoFrame) {
    if (!this._firstFrame) {
      this.msgbox("", "", "");
      this._firstFrame = true;
    }
    if (!vf.vp9s || !vf.vp9s.frames.length) return;
    if (this._videoQueue.length > 1) {
      // 丢弃积压的旧帧
      this._videoQueue.splice(0, this._videoQueue.length - 1);
    }
    this._videoQueue.push(vf);
    if (!this._decoding) {
      this._processVideoQueue();
    }
  }

  async _processVideoQueue() {
    this._decoding = true;
    while (this._videoQueue.length) {
      const vf = this._videoQueue.shift()!;
      try {
        await this._decodeOneFrame(vf);
      } catch (e) {
        console.error(e);
      }
    }
    this._decoding = false;
  }

  _decodeOneFrame(vf: message.VideoFrame): Promise<void> {
    return new Promise((resolve) => {
      const dec = this._videoDecoder;
      const frames = vf.vp9s?.frames || [];
      const n = frames.length;
      if (!dec || !n) {
        if (n) this.sendVideoReceived();
        resolve();
        return;
      }
      const tm = new Date().getTime();
      let i = 0;
      let done = false;
      let guardTimer: any = 0;
      const finish = () => {
        if (done) return;
        done = true;
        if (guardTimer) clearTimeout(guardTimer);
        this.sendVideoReceived();
        resolve();
      };
      frames.forEach((f) => {
        // 直接传入精确尺寸的 ArrayBuffer, 避免 f.data.buffer 携带多余数据
        const buf = f.data.byteOffset === 0 && f.data.byteLength === f.data.buffer.byteLength
          ? (f.data.buffer as ArrayBuffer)
          : f.data.slice().buffer;
        dec.processFrame(buf, (ok: any) => {
          i++;
          if (ok && dec.frameBuffer && i == n) {
            this.draw(dec.frameBuffer);
            const elapsed = new Date().getTime() - tm;
            this._videoTestSpeed[1] += elapsed;
            this._videoTestSpeed[0] += 1;
            if (this._videoTestSpeed[0] >= 30) {
              console.log(
                "video decoder: " +
                  parseInt(
                    "" + this._videoTestSpeed[1] / this._videoTestSpeed[0]
                  )
              );
              this._videoTestSpeed = [0, 0];
            }
          }
          if (i == n) finish();
        });
      });
      // 兜底: 解码器回调异常时避免流水线卡死
      guardTimer = setTimeout(finish, 3000);
    });
  }

  handlePeerInfo(pi: message.PeerInfo) {
    this._peerInfo = pi;
    if (!this._isFileTransfer) {
      if (pi.displays.length == 0) {
        this.msgbox("error", "Remote Error", "No Display");
        return;
      }
      this.msgbox("success", "Successful", "Connected, waiting for image...");
    }
    // Dart 文件页按该字段判断进入文件管理界面
    const payload: any = pi;
    if (this._isFileTransfer) payload.is_file_transfer = "true";
    globals.pushEvent("peer_info", payload);
    globals.updateClient(this._id, {
      authorized: true,
      is_file_transfer: this._isFileTransfer,
      name: pi.username || pi.hostname || "",
    });
    if (this._isFileTransfer) {
      globals.showUploadButton && globals.showUploadButton();
    } else {
      const p = this.shouldAutoLogin();
      if (p) this.inputOsPassword(p);
    }
    const username = this.getOption("info")?.username;
    if (username && !pi.username) pi.username = username;
    this.setOption("info", pi);
    if (this.getRemember()) {
      if (this._password?.length) {
        const p = this._password.toString();
        if (p != this.getOption("password")) {
          this.setOption("password", p);
          console.log("remember password of " + this._id);
        }
      }
    } else {
      this.setOption("password", undefined);
    }
  }

  shouldAutoLogin(): string {
    const l = this.getOption("lock-after-session-end");
    const a = !!this.getOption("auto-login");
    const p = this.getOption("os-password");
    if (p && l && a) {
      return p;
    }
    return "";
  }

  handleMisc(misc: message.Misc) {
    if (misc.audio_format) {
      globals.initAudio(
        misc.audio_format.channels,
        misc.audio_format.sample_rate
      );
    } else if (misc.chat_message) {
      // Dart 侧监听的事件名为 chat_client_mode / chat_server_mode
      globals.pushEvent("chat_client_mode", { text: misc.chat_message.text });
    } else if (misc.permission_info) {
      const p = misc.permission_info;
      console.info("Change permission " + p.permission + " -> " + p.enabled);
      let name;
      switch (p.permission) {
        case message.PermissionInfo_Permission.Keyboard:
          name = "keyboard";
          break;
        case message.PermissionInfo_Permission.Clipboard:
          name = "clipboard";
          break;
        case message.PermissionInfo_Permission.Audio:
          name = "audio";
          break;
        default:
          return;
      }
      globals.pushEvent("permission", { [name]: p.enabled });
    } else if (misc.switch_display) {
      this.loadVideoDecoder();
      globals.pushEvent("switch_display", misc.switch_display);
    } else if (misc.close_reason) {
      this.msgbox("error", "Connection Error", misc.close_reason);
      this.close();
      return false;
    }
    return true;
  }

  getRemember(): Boolean {
    return this._options["remember"] || false;
  }

  setRemember(v: Boolean) {
    this.setOption("remember", v);
  }

  getOption(name: string): any {
    return this._options[name];
  }

  // 选项写回: 通过 globals 的节流持久化, 避免每次按键都全量序列化 localStorage
  setOption(name: string, value: any) {
    if (value == undefined) {
      delete this._options[name];
    } else {
      this._options[name] = value;
    }
    this._options["tm"] = new Date().getTime();
    globals.savePeer(this._id, this._options);
  }

  inputKey(
    name: string,
    down: boolean,
    press: boolean,
    alt: Boolean,
    ctrl: Boolean,
    shift: Boolean,
    command: Boolean
  ) {
    const key_event = mapKey(name, globals.isDesktop());
    if (!key_event) return;
    if (alt && (name == "VK_MENU" || name == "RAlt")) {
      alt = false;
    }
    if (ctrl && (name == "VK_CONTROL" || name == "RControl")) {
      ctrl = false;
    }
    if (shift && (name == "VK_SHIFT" || name == "RShift")) {
      shift = false;
    }
    if (command && (name == "Meta" || name == "RWin")) {
      command = false;
    }
    key_event.down = down;
    key_event.press = press;
    key_event.modifiers = this.getMod(alt, ctrl, shift, command);
    this._ws?.sendMessage({ key_event });
  }

  ctrlAltDel() {
    const key_event = message.KeyEvent.fromPartial({ down: true });
    if (this._peerInfo?.platform == "Windows") {
      key_event.control_key = message.ControlKey.CtrlAltDel;
    } else {
      key_event.control_key = message.ControlKey.Delete;
      key_event.modifiers = this.getMod(true, true, false, false);
    }
    this._ws?.sendMessage({ key_event });
  }

  inputString(seq: string) {
    const key_event = message.KeyEvent.fromPartial({ seq });
    this._ws?.sendMessage({ key_event });
  }

  switchDisplay(display: number) {
    const switch_display = message.SwitchDisplay.fromPartial({ display });
    const misc = message.Misc.fromPartial({ switch_display });
    this._ws?.sendMessage({ misc });
  }

  async inputOsPassword(seq: string) {
    this.inputMouse();
    await sleep(50);
    this.inputMouse(0, 3, 3);
    await sleep(50);
    this.inputMouse(1 | (1 << 3));
    this.inputMouse(2 | (1 << 3));
    await sleep(1200);
    const key_event = message.KeyEvent.fromPartial({ press: true, seq });
    this._ws?.sendMessage({ key_event });
  }

  lockScreen() {
    const key_event = message.KeyEvent.fromPartial({
      down: true,
      control_key: message.ControlKey.LockScreen,
    });
    this._ws?.sendMessage({ key_event });
  }

  getMod(alt: Boolean, ctrl: Boolean, shift: Boolean, command: Boolean) {
    const mod: message.ControlKey[] = [];
    if (alt) mod.push(message.ControlKey.Alt);
    if (ctrl) mod.push(message.ControlKey.Control);
    if (shift) mod.push(message.ControlKey.Shift);
    if (command) mod.push(message.ControlKey.Meta);
    return mod;
  }

  inputMouse(
    mask: number = 0,
    x: number = 0,
    y: number = 0,
    alt: Boolean = false,
    ctrl: Boolean = false,
    shift: Boolean = false,
    command: Boolean = false
  ) {
    const mouse_event = message.MouseEvent.fromPartial({
      mask,
      x,
      y,
      modifiers: this.getMod(alt, ctrl, shift, command),
    });
    this._ws?.sendMessage({ mouse_event });
  }

  toggleOption(name: string) {
    const v = !this._options[name];
    const option = message.OptionMessage.fromPartial({});
    const v2 = v
      ? message.OptionMessage_BoolOption.Yes
      : message.OptionMessage_BoolOption.No;
    switch (name) {
      case "show-remote-cursor":
        option.show_remote_cursor = v2;
        break;
      case "disable-audio":
        option.disable_audio = v2;
        break;
      case "disable-clipboard":
        option.disable_clipboard = v2;
        break;
      case "lock-after-session-end":
        option.lock_after_session_end = v2;
        break;
      case "privacy-mode":
        option.privacy_mode = v2;
        break;
      case "block-input":
        option.block_input = message.OptionMessage_BoolOption.Yes;
        break;
      case "unblock-input":
        option.block_input = message.OptionMessage_BoolOption.No;
        break;
      default:
        return;
    }
    if (name.indexOf("block-input") < 0) this.setOption(name, v);
    const misc = message.Misc.fromPartial({ option });
    this._ws?.sendMessage({ misc });
  }

  getImageQuality() {
    return this.getOption("image-quality");
  }

  getImageQualityEnum(
    value: string,
    ignoreDefault: Boolean
  ): message.ImageQuality | undefined {
    switch (value) {
      case "low":
        return message.ImageQuality.Low;
      case "best":
        return message.ImageQuality.Best;
      case "balanced":
        return ignoreDefault ? undefined : message.ImageQuality.Balanced;
      default:
        return undefined;
    }
  }

  setImageQuality(value: string) {
    this.setOption("image-quality", value);
    const image_quality = this.getImageQualityEnum(value, false);
    if (image_quality == undefined) return;
    const option = message.OptionMessage.fromPartial({ image_quality });
    const misc = message.Misc.fromPartial({ option });
    this._ws?.sendMessage({ misc });
  }

  loadVideoDecoder() {
    this._videoDecoder?.close();
    this._videoDecoder = undefined;
    loadVp9((decoder: any) => {
      this._videoDecoder = decoder;
      console.log("vp9 loaded");
    });
  }

  // ==================== 文件传输 ====================

  sendChat(text: string) {
    const misc = message.Misc.fromPartial({
      chat_message: message.ChatMessage.fromPartial({ text }),
    });
    this._ws?.sendMessage({ misc });
  }

  // 读取远端目录
  readRemoteDir(json: string) {
    try {
      const n = JSON.parse(json);
      if (n.path) this._remoteDir = n.path;
      const file_action = message.FileAction.fromPartial({
        read_dir: message.ReadDir.fromPartial({
          path: n.path,
          include_hidden: toBool(n.include_hidden) || toBool(n.show_hidden),
        }),
      });
      this._ws?.sendMessage({ file_action });
    } catch (e) {
      console.error("Failed to read remote dir:", e);
    }
  }

  // 递归读取远端目录(删除前收集)
  readDirRecursive(json: string) {
    try {
      const n = JSON.parse(json);
      if (n.is_remote !== undefined && !toBool(n.is_remote)) return;
      const file_action = message.FileAction.fromPartial({
        all_files: message.ReadAllFiles.fromPartial({
          id: Number(n.id) || 0,
          path: n.path,
          include_hidden: toBool(n.include_hidden) || toBool(n.show_hidden),
        }),
      });
      this._ws?.sendMessage({ file_action });
    } catch (e) {
      console.error("Failed to read dir recursive:", e);
    }
  }

  // Dart 的 is_remote: "true" 表示操作远端(下载/远端目录操作), "false" 表示本地
  createDir(json: string) {
    try {
      const n = JSON.parse(json);
      if (n.is_remote !== undefined && !toBool(n.is_remote)) return;
      const file_action = message.FileAction.fromPartial({
        create: message.FileDirCreate.fromPartial({
          id: Number(n.id) || 0,
          path: n.path,
        }),
      });
      this._ws?.sendMessage({ file_action });
    } catch (e) {
      console.error("Failed to create dir:", e);
    }
  }

  removeFile(json: string) {
    try {
      const n = JSON.parse(json);
      if (n.is_remote !== undefined && !toBool(n.is_remote)) return;
      const file_action = message.FileAction.fromPartial({
        remove_file: message.FileRemoveFile.fromPartial({
          id: Number(n.id) || 0,
          path: n.path,
          file_num: Number(n.file_num) || 0,
        }),
      });
      this._ws?.sendMessage({ file_action });
    } catch (e) {
      console.error("Failed to remove file:", e);
    }
  }

  removeAllEmptyDirs(json: string) {
    try {
      const n = JSON.parse(json);
      if (n.is_remote !== undefined && !toBool(n.is_remote)) return;
      const file_action = message.FileAction.fromPartial({
        remove_dir: message.FileRemoveDir.fromPartial({
          id: Number(n.id) || 0,
          path: n.path,
          recursive: true,
        }),
      });
      this._ws?.sendMessage({ file_action });
    } catch (e) {
      console.error("Failed to remove empty dirs:", e);
    }
  }

  cancelJob(id: any) {
    const jid = Number(id) || 0;
    delete this._fileJobs[jid];
    const file_action = message.FileAction.fromPartial({
      cancel: message.FileTransferCancel.fromPartial({ id: jid }),
    });
    this._ws?.sendMessage({ file_action });
  }

  // 覆盖确认: 继续传输 / 跳过
  confirmOverrideFile(json: string) {
    try {
      const n = JSON.parse(json);
      const need = toBool(n.need_override);
      const id = Number(n.id) || 0;
      const file_action = message.FileAction.fromPartial({
        send_confirm: message.FileTransferSendConfirmRequest.fromPartial({
          id,
          file_num: Number(n.file_num) || 0,
          offset_blk: need ? 0 : undefined,
          skip: need ? undefined : true,
        }),
      });
      this._ws?.sendMessage({ file_action });
      const job = this._fileJobs[id];
      if (job && job.isUpload) {
        if (need) {
          job.confirmed = true;
          this._uploadSendBlocks(job);
        } else {
          this._uploadBegin(job, job.curFile + 1);
        }
      }
    } catch (e) {
      console.error("Failed to confirm override:", e);
    }
  }

  // 页面内上传入口(浮动按钮调用): 上传到当前远端目录
  async uploadFiles() {
    const id = (Date.now() % 1000000000) + 1;
    await this._startUpload(this._remoteDir || "", id, 0);
  }

  // 发送文件: Dart 侧语义 is_remote="true" 表示源在远端(下载), "false" 表示上传
  async sendFiles(json: string) {
    try {
      const n = JSON.parse(json);
      const id = Number(n.id) || 0;
      const isRemote = toBool(n.is_remote);
      const includeHidden = toBool(n.include_hidden) || toBool(n.show_hidden);
      if (isRemote) {
        this._startDownload(id, n.path || "", includeHidden, Number(n.file_num) || 0);
      } else {
        await this._startUpload(n.path || this._remoteDir || "", id, Number(n.file_num) || 0);
      }
    } catch (e) {
      console.error("Failed to send files:", e);
    }
  }

  // 下载: 请对端发送 path 指定的文件
  _startDownload(id: number, path: string, includeHidden: boolean, fileNum: number) {
    this._fileJobs[id] = {
      id,
      isUpload: false,
      remotePath: path,
      entries: [],
      files: {},
      uploads: [],
      lastProgress: 0,
      curFile: 0,
      sending: false,
      confirmed: false,
      blkId: 0,
      sentBytes: 0,
    };
    const file_action = message.FileAction.fromPartial({
      send: message.FileTransferSendRequest.fromPartial({
        id,
        path,
        include_hidden: includeHidden,
        file_num: fileNum,
      }),
    });
    this._ws?.sendMessage({ file_action });
  }

  // 上传: 浏览器选择本地文件, 发送到远端 targetDir 目录
  async _startUpload(targetDir: string, id: number, fileNum: number) {
    const picked = await pickLocalFiles();
    if (!picked.length) {
      globals.pushEvent("job_done", { id: String(id), file_num: "-1" });
      return;
    }
    const entries: message.FileEntry[] = [];
    const uploads: UploadFile[] = [];
    for (let i = 0; i < picked.length; i++) {
      const f = picked[i];
      const data = new Uint8Array(await f.arrayBuffer());
      entries.push(
        message.FileEntry.fromPartial({
          entry_type: message.FileType.File,
          name: f.name,
          is_hidden: false,
          size: data.length,
          modified_time: Math.floor(f.lastModified / 1000),
        })
      );
      uploads.push({ name: f.name, data, lastModified: f.lastModified });
    }
    const job: FileJob = {
      id,
      isUpload: true,
      remotePath: targetDir,
      entries,
      files: {},
      uploads,
      lastProgress: 0,
      curFile: 0,
      sending: false,
      confirmed: false,
      blkId: 0,
      sentBytes: 0,
    };
    this._fileJobs[id] = job;
    const file_action = message.FileAction.fromPartial({
      receive: message.FileTransferReceiveRequest.fromPartial({
        id,
        path: targetDir,
        files: entries,
        file_num: fileNum,
      }),
    });
    this._ws?.sendMessage({ file_action });
    this._uploadBegin(job, fileNum);
  }

  // 对端版本 >= 1.1.10 才支持覆盖检测(digest / send_confirm 握手)
  _overwriteDetection(): boolean {
    return compareVersion(this._peerInfo?.version || "", "1.1.10") >= 0;
  }

  // 开始处理上传任务中的第 fileIdx 个文件
  _uploadBegin(job: FileJob, fileIdx: number) {
    job.curFile = fileIdx;
    job.confirmed = false;
    job.sending = false;
    job.blkId = 0;
    job.sentBytes = 0;
    if (fileIdx >= job.uploads.length) {
      this._uploadDone(job);
      return;
    }
    const f = job.uploads[fileIdx];
    if (this._overwriteDetection()) {
      // 先发 digest, 等对端 send_confirm 后再发数据
      this._ws?.sendMessage({
        file_response: message.FileResponse.fromPartial({
          digest: message.FileTransferDigest.fromPartial({
            id: job.id,
            file_num: fileIdx,
            last_modified: Math.floor(f.lastModified / 1000),
            file_size: f.data.length,
          }),
        }),
      });
    } else {
      this._uploadSendBlocks(job);
    }
  }

  _uploadDone(job: FileJob) {
    // 先通知对端写结束, 等对端回 FileResponse.done 后再收尾(_onUploadAck)
    job.sending = true;
    this._ws?.sendMessage({
      file_response: message.FileResponse.fromPartial({
        done: message.FileTransferDone.fromPartial({
          id: job.id,
          file_num: job.uploads.length,
        }),
      }),
    });
  }

  _onUploadAck(job: FileJob, fileNum: number) {
    delete this._fileJobs[job.id];
    globals.pushEvent("job_done", {
      id: String(job.id),
      file_num: String(fileNum),
    });
  }

  // 按 128KB 分块发送当前文件, 完成后自动进入下一个文件
  _uploadSendBlocks(job: FileJob) {
    if (job.sending) return;
    job.sending = true;
    const fileNum = job.curFile;
    const f = job.uploads[fileNum];
    const total = f.data.length;
    let offset = job.sentBytes;
    const step = () => {
      // 任务被取消或连接已关闭
      if (this._fileJobs[job.id] !== job) return;
      // 发送缓冲积压时等待, 避免把整文件一次性塞进内存
      if ((this._ws?.bufferedAmount?.() ?? 0) > 4 * 1024 * 1024) {
        setTimeout(step, 20);
        return;
      }
      if (offset >= total) {
        job.sending = false;
        this._uploadBegin(job, fileNum + 1);
        return;
      }
      const end = Math.min(offset + BLOCK_SIZE, total);
      this._ws?.sendMessage({
        file_response: message.FileResponse.fromPartial({
          block: message.FileTransferBlock.fromPartial({
            id: job.id,
            file_num: fileNum,
            data: f.data.subarray(offset, end),
            compressed: false,
            blk_id: job.blkId,
          }),
        }),
      });
      offset = end;
      job.blkId += 1;
      job.sentBytes = offset;
      const now = new Date().getTime();
      if (now - job.lastProgress > 200) {
        job.lastProgress = now;
        globals.pushEvent("job_progress", {
          id: String(job.id),
          file_num: String(fileNum),
          speed: "0",
          finished_size: String(offset),
        });
      }
      // 让出主线程, 避免一次性灌满发送缓冲
      setTimeout(step, 0);
    };
    step();
  }

  handleFileAction(action: message.FileAction) {
    const c = action.send_confirm;
    if (!c) return;
    const job = this._fileJobs[c.id];
    if (!job || !job.isUpload) return;
    if (c.file_num !== job.curFile) return;
    if (c.skip) {
      // 对端要求跳过当前文件
      this._uploadBegin(job, job.curFile + 1);
      return;
    }
    job.confirmed = true;
    this._uploadSendBlocks(job);
  }

  async handleFileResponse(res: message.FileResponse) {
    if (res.dir) {
      const dir = res.dir;
      if (dir.path) this._remoteDir = dir.path;
      const job = this._fileJobs[dir.id];
      if (job) job.entries = dir.entries || [];
      globals.pushEvent("file_dir", {
        value: {
          id: dir.id,
          path: dir.path,
          entries: dir.entries || [],
        },
        is_local: "false",
      });
      return;
    }
    if (res.digest) {
      const d = res.digest;
      const job = this._fileJobs[d.id];
      if (!job) return;
      if (d.is_upload) {
        // 对端(接收方)发现同名文件: 交给 Dart 弹窗确认覆盖
        if (job.isUpload && d.file_num === job.curFile) {
          const uf = job.uploads[d.file_num];
          globals.pushEvent("override_file_confirm", {
            id: String(d.id),
            file_num: String(d.file_num),
            read_path: joinRemotePath(job.remotePath || "", uf ? uf.name : ""),
            is_upload: "true",
            is_identical: "false",
          });
        }
      } else {
        // 下载: 从 0 开始接收
        if (job.isUpload) return;
        job.files[d.file_num] = { chunks: [], size: d.file_size, received: 0 };
        this._ws?.sendMessage({
          file_action: message.FileAction.fromPartial({
            send_confirm: message.FileTransferSendConfirmRequest.fromPartial({
              id: d.id,
              file_num: d.file_num,
              offset_blk: 0,
            }),
          }),
        });
      }
      return;
    }
    if (res.block) {
      const b = res.block;
      const job = this._fileJobs[b.id];
      if (!job) return;
      let f = job.files[b.file_num];
      if (!f) {
        f = { chunks: [], size: 0, received: 0 };
        job.files[b.file_num] = f;
      }
      let data: Uint8Array | undefined = b.data;
      if (b.compressed) {
        try {
          data = await decompress(b.data);
        } catch (e) {
          console.error("decompress block failed", e);
          data = undefined;
        }
      }
      if (data) {
        f.chunks.push(data);
        f.received += data.length;
      }
      const now = new Date().getTime();
      if (now - job.lastProgress > 200) {
        job.lastProgress = now;
        globals.pushEvent("job_progress", {
          id: String(b.id),
          file_num: String(b.file_num),
          speed: "0",
          finished_size: String(f.received),
        });
      }
      return;
    }
    if (res.done) {
      const d = res.done;
      const job = this._fileJobs[d.id];
      if (!job) {
        // remove_file / create_dir / remove_dir 等目录操作的完成回执:
        // Dart 用 P5 等待器(5s 超时)等 job_done/job_error, 必须转发
        globals.pushEvent("job_done", {
          id: String(d.id),
          file_num: String(d.file_num),
        });
        return;
      }
      if (job.isUpload) {
        this._onUploadAck(job, d.file_num);
        return;
      }
      // 下载完成: 保存该任务已收到的所有文件
      for (const key of Object.keys(job.files)) {
        const k = Number(key);
        const f = job.files[k];
        if (f && f.chunks.length) {
          const rawName = job.entries[k]?.name || "file_" + k;
          // 浏览器单文件下载不允许路径分隔符
          const name = rawName.replace(/[\\/]/g, "_");
          globals.saveFile(name, f.chunks);
        }
      }
      delete this._fileJobs[d.id];
      globals.pushEvent("job_done", {
        id: String(d.id),
        file_num: String(d.file_num),
      });
      return;
    }
    if (res.error) {
      const e = res.error;
      delete this._fileJobs[e.id];
      globals.pushEvent("job_error", {
        id: String(e.id),
        file_num: String(e.file_num),
        err: String(e.error || ""),
      });
    }
  }
}

// 浏览器选择本地文件
async function pickLocalFiles(): Promise<File[]> {
  const w = window as any;
  try {
    if (w.showOpenFilePicker) {
      const handles = await w.showOpenFilePicker({ multiple: true });
      const files: File[] = [];
      for (const h of handles) files.push(await h.getFile());
      return files;
    }
  } catch (e) {
    console.warn("showOpenFilePicker cancelled/failed", e);
    return [];
  }
  return new Promise((resolve) => {
    const input = document.createElement("input");
    input.type = "file";
    input.multiple = true;
    input.onchange = () => {
      resolve(input.files ? Array.from(input.files) : []);
    };
    input.click();
  });
}

// 测速只在已登录/分享访客的标签页、且未配置自定义服务器时执行, 且只采用最快节点
function testDelay() {
  if (!isLoggedIn() && !getSharePeerId()) return;
  if (sessionGet("custom-rendezvous-server")) return;
  let best = "";
  let bestDelay = Number.MAX_VALUE;
  let pending = HOSTS.length;
  HOSTS.forEach((host) => {
    const now = new Date().getTime();
    new Websock(getrUriFromRs(host), true)
      .open()
      .then((ws) => {
        const delay = new Date().getTime() - now;
        console.log("latency of " + host + ": " + delay);
        if (delay < bestDelay) {
          bestDelay = delay;
          best = host;
        }
        ws.close();
      })
      .catch(() => {})
      .finally(() => {
        pending -= 1;
        if (pending === 0 && best) {
          HOST = best;
          sessionSet("rendezvous-server", best);
        }
      });
  });
}

testDelay();

function getDefaultUri(isRelay: Boolean = false): string {
  const host = sessionGet("custom-rendezvous-server");
  return getrUriFromRs(host || HOST, isRelay);
}

function getrUriFromRs(
  uri: string,
  isRelay: Boolean = false,
  roffset: number = 0
): string {
  if (uri.indexOf(":") > 0) {
    const tmp = uri.split(":");
    const port = parseInt(tmp[1]);
    uri = tmp[0] + ":" + (port + (isRelay ? roffset || 3 : 2));
  } else {
    uri += ":" + (PORT + (isRelay ? 3 : 2));
  }
  return SCHEMA + uri;
}

function hash(datas: (string | Uint8Array)[]): Uint8Array {
  const hasher = new sha256.Hash();
  datas.forEach((data) => {
    if (typeof data == "string") {
      data = new TextEncoder().encode(data);
    }
    return hasher.update(data);
  });
  return hasher.digest();
}

function compareVersion(a: string, b: string): number {
  const pa = (a || "").replace(/^v/i, "").split(".").map((x) => parseInt(x, 10) || 0);
  const pb = (b || "").replace(/^v/i, "").split(".").map((x) => parseInt(x, 10) || 0);
  const n = Math.max(pa.length, pb.length);
  for (let i = 0; i < n; i++) {
    const x = pa[i] || 0;
    const y = pb[i] || 0;
    if (x !== y) return x > y ? 1 : -1;
  }
  return 0;
}
