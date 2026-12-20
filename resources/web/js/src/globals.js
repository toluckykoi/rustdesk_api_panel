import Connection from "./connection";
import _sodium from "libsodium-wrappers";
import {loadVp9} from "./codec";
import {checkIfRetry, version} from "./gen_js_from_hbb";
import {initZstd, translate} from "./common";
import PCMPlayer from "pcm-player";
import {getServerConf, sessionGet, sessionSet, SESSION_KEYS, clearSessionCache, isLoggedIn, getSharePeerId, dropShareGrant} from "./ljw";

window.myconsole = (...args) => {
    console.log(args);
}
window.curConn = undefined;
window.isMobile = () => {
    return /(android|bb\d+|meego).+mobile|avantgo|bada\/|blackberry|blazer|compal|elaine|fennec|hiptop|iemobile|ip(hone|od)|ipad|iris|kindle|Android|Silk|lge |maemo|midp|mmp|netfront|opera m(ob|in)i|palm( os)?|phone|p(ixi|re)\/|plucker|pocket|psp|series(4|6)0|symbian|treo|up\.(browser|link)|vodafone|wap|windows (ce|phone)|xda|xiino/i.test(navigator.userAgent)
        || /1207|6310|6590|3gso|4thp|50[1-6]i|770s|802s|a wa|abac|ac(er|oo|s\-)|ai(ko|rn)|al(av|ca|co)|amoi|an(ex|ny|yw)|aptu|ar(ch|go)|as(te|us)|attw|au(di|\-m|r |s )|avan|be(ck|ll|nq)|bi(lb|rd)|bl(ac|az)|br(e|v)w|bumb|bw\-(n|u)|c55\/|capi|ccwa|cdm\-|cell|chtm|cldc|cmd\-|co(mp|nd)|craw|da(it|ll|ng)|dbte|dc\-s|devi|dica|dmob|do(c|p)o|ds(12|\-d)|el(49|ai)|em(l2|ul)|er(ic|k0)|esl8|ez([4-7]0|os|wa|ze)|fetc|fly(\-|_)|g1 u|g560|gene|gf\-5|g\-mo|go(\.w|od)|gr(ad|un)|haie|hcit|hd\-(m|p|t)|hei\-|hi(pt|ta)|hp( i|ip)|hs\-c|ht(c(\-| |_|a|g|p|s|t)|tp)|hu(aw|tc)|i\-(20|go|ma)|i230|iac( |\-|\/)|ibro|idea|ig01|ikom|im1k|inno|ipaq|iris|ja(t|v)a|jbro|jemu|jigs|kddi|keji|kgt( |\/)|klon|kpt |kwc\-|kyo(c|k)|le(no|xi)|lg( g|\/(k|l|u)|50|54|\-[a-w])|libw|lynx|m1\-w|m3ga|m50\/|ma(te|ui|xo)|mc(01|21|ca)|m\-cr|me(rc|ri)|mi(o8|oa|ts)|mmef|mo(01|02|bi|de|do|t(\-| |o|v)|zz)|mt(50|p1|v )|mwbp|mywa|n10[0-2]|n20[2-3]|n30(0|2)|n50(0|2|5)|n7(0(0|1)|10)|ne((c|m)\-|on|tf|wf|wg|wt)|nok(6|i)|nzph|o2im|op(ti|wv)|oran|owg1|p800|pan(a|d|t)|pdxg|pg(13|\-([1-8]|c))|phil|pire|pl(ay|uc)|pn\-2|po(ck|rt|se)|prox|psio|pt\-g|qa\-a|qc(07|12|21|32|60|\-[2-7]|i\-)|qtek|r380|r600|raks|rim9|ro(ve|zo)|s55\/|sa(ge|ma|mm|ms|ny|va)|sc(01|h\-|oo|p\-)|sdk\/|se(c(\-|0|1)|47|mc|nd|ri)|sgh\-|shar|sie(\-|m)|sk\-0|sl(45|id)|sm(al|ar|b3|it|t5)|so(ft|ny)|sp(01|h\-|v\-|v )|sy(01|mb)|t2(18|50)|t6(00|10|18)|ta(gt|lk)|tcl\-|tdg\-|tel(i|m)|tim\-|t\-mo|to(pl|sh)|ts(70|m\-|m3|m5)|tx\-9|up(\.b|g1|si)|utst|v400|v750|veri|vi(rg|te)|vk(40|5[0-3]|\-v)|vm40|voda|vulc|vx(52|53|60|61|70|80|81|83|85|98)|w3c(\-| )|webc|whit|wi(g |nc|nw)|wmlb|wonu|x700|yas\-|your|zeto|zte\-/i.test(navigator.userAgent.substr(0, 4));
}

export function isDesktop() {
    return !isMobile();
}

export function msgbox(type, title, text) {
    if (!type || (type == 'error' && !text)) return;
    // Flutter 侧只在会话页注册 onGlobalEvent, 首页阶段不存在该回调;
    // 直接调用会抛 ReferenceError, 这里静默忽略
    if (typeof onGlobalEvent !== 'function') {
        console.warn('msgbox skipped (onGlobalEvent not ready):', type, title, text);
        return;
    }
    const text2 = text.toLowerCase();
    var hasRetry = checkIfRetry(type, title, text) ? 'true' : '';
    onGlobalEvent(JSON.stringify({name: 'msgbox', type, title, text, hasRetry}));
}

function jsonfyForDart(payload) {
    var tmp = {};
    for (const [key, value] of Object.entries(payload)) {
        if (!key) continue;
        if (value instanceof Uint8Array) {
            tmp[key] = '[' + value.toString() + ']';
        } else if (typeof value === 'string') {
            // 字符串原样传递: Dart 侧多数字段直接按字符串比较/显示,
            // 再 JSON.stringify 一次会多出一层引号
            tmp[key] = value;
        } else {
            tmp[key] = JSON.stringify(value);
        }
    }
    return tmp;
}

export function pushEvent(name, payload) {
    payload = jsonfyForDart(payload);
    payload.name = name;
    onGlobalEvent(JSON.stringify(payload));
}

// 不经 jsonfyForDart 的事件: 用于需要 Dart 侧拿到原始字符串的场景(聊天文本等),
// 否则字符串会被再包一层引号显示出来
export function pushEventRaw(name, payload) {
    payload.name = name;
    onGlobalEvent(JSON.stringify(payload));
}

let yuvWorker;
let yuvCanvas;
let gl;
let pixels;
let flipPixels;
let oldSize;
if (YUVCanvas.WebGLFrameSink.isAvailable()) {
    var canvas = document.createElement('canvas');
    yuvCanvas = YUVCanvas.attach(canvas, {webGL: true});
    gl = canvas.getContext("webgl");
} else {
    yuvWorker = new Worker("./yuv.js");
}
let testSpeed = [0, 0];

export function draw(frame) {
    if (yuvWorker) {
        // frame's (y/u/v).bytes already detached, can not transferrable any more.
        yuvWorker.postMessage(frame);
    } else {
        const tm0 = performance.now();
        yuvCanvas.drawFrame(frame);
        const width = canvas.width;
        const height = canvas.height;
        if (!width || !height) return;
        const size = width * height * 4;
        if (size != oldSize) {
            pixels = new Uint8Array(size);
            flipPixels = new Uint8Array(size);
            oldSize = size;
        }
        // 同步回读整帧(WebGL 只有这一种取回方式), 随后把行顺序翻转:
        // GL 帧缓冲原点在左下, Dart 侧按左上解码。整行 memcpy 是这里最快的做法,
        // 比逐像素交换少一半以上的内存访问, 也不再产生逐行 subarray 的额外开销。
        gl.readPixels(0, 0, width, height, gl.RGBA, gl.UNSIGNED_BYTE, pixels);
        const row = width * 4;
        if (height === 1) {
            flipPixels.set(pixels);
        } else {
            const end = (height - 1) * row;
            for (let i = 0; i < size; i += row) {
                flipPixels.set(pixels.subarray(i, i + row), end - i);
            }
        }
        onRgba(flipPixels);
        if (window.__wc_debug) {
            testSpeed[1] += performance.now() - tm0;
            testSpeed[0] += 1;
            if (testSpeed[0] > 30) {
                console.log('gl: ' + parseInt('' + testSpeed[1] / testSpeed[0]));
                testSpeed = [0, 0];
            }
        }
    }
    /*
    var testCanvas = document.getElementById("test-yuv-decoder-canvas");
    if (testCanvas && currentFrame) {
      var ctx = testCanvas.getContext("2d");
      testCanvas.width = frame.format.displayWidth;
      testCanvas.height = frame.format.displayHeight;
      var img = ctx.createImageData(testCanvas.width, testCanvas.height);
      img.data.set(currentFrame);
      ctx.putImageData(img, 0, 0);
    }
    */
}

export function sendOffCanvas(c) {
    let canvas = c.transferControlToOffscreen();
    yuvWorker.postMessage({canvas}, [canvas]);
}

export function setConn(conn) {
    window.curConn = conn;
}

export function getConn() {
    return window.curConn;
}

export async function startConn(id) {
    setByName('remote_id', id);
    await curConn.start(id);
}

// 文件传输模式连接: 与普通远程桌面连接共用同一套信令, 只是 conn_type 不同
export async function startFileTransferConn(id) {
    setByName('remote_id', id);
    await curConn.start(id, true);
}

// ==================== 多客户端状态(文件页/聊天页依赖) ====================
const clients = {};

export function registerClient(id, info) {
    clients[id] = Object.assign({
        id,
        authorized: false,
        is_file_transfer: false,
        name: '',
        peer_id: id,
        keyboard: true,
        clipboard: true,
        audio: true,
    }, clients[id] || {}, info || {});
}

export function updateClient(id, patch) {
    if (!clients[id]) return;
    Object.assign(clients[id], patch);
}

export function removeClient(id) {
    delete clients[id];
}

export function getClientsState() {
    return clients;
}

export function getConnectStatue() {
    let n = 0;
    for (const k in clients) {
        if (clients[k] && clients[k].authorized) n += 1;
    }
    return n;
}

export function checkClientsLength(n) {
    const want = parseInt(n, 10);
    const keys = Object.keys(clients);
    if (!isNaN(want) && want === keys.length) return '';
    return JSON.stringify(clients);
}

// ==================== 本地文件(浏览器受限) ====================
// 浏览器无法同步读取本地目录, 因此本地面板返回空目录;
// 上传走页面右下角的上传按钮(见 connection.ts)或 Dart 触发的 send_files。
export function getHomeDir() {
    return '';
}

export function readLocalDirSync(json) {
    let path = '';
    try {
        path = JSON.parse(json).path || '';
    } catch (e) {
        path = '';
    }
    return JSON.stringify({ id: 0, path: path, entries: [] });
}

// 右下角上传浮动按钮: 浏览器侧没有本地文件窗格, 上传由此入口触发
let uploadBtn = null;

export function showUploadButton() {
    if (uploadBtn) {
        uploadBtn.style.display = 'flex';
        return;
    }
    const btn = document.createElement('div');
    btn.textContent = '\u2B06 上传文件';
    btn.title = 'Upload files to remote';
    btn.style.cssText = 'position:fixed;right:24px;bottom:24px;z-index:2147483647;'
        + 'display:flex;align-items:center;justify-content:center;'
        + 'padding:10px 18px;border-radius:24px;cursor:pointer;user-select:none;'
        + 'background:#024eff;color:#fff;font-size:14px;font-family:sans-serif;'
        + 'box-shadow:0 4px 14px rgba(2,78,255,.35);';
    btn.addEventListener('click', (e) => {
        e.stopPropagation();
        e.preventDefault();
        window.curConn?.uploadFiles?.();
    });
    document.body.appendChild(btn);
    uploadBtn = btn;
}

export function hideUploadButton() {
    if (uploadBtn) uploadBtn.style.display = 'none';
}

export function close() {
    getConn()?.close();
    setConn(undefined);
}

export function newConn() {
    window.curConn?.close();
    const conn = new Connection();
    setConn(conn);
    return conn;
}

let sodium;

export async function verify(signed, pk) {
    if (!sodium) {
        await _sodium.ready;
        sodium = _sodium;
    }
    if (typeof pk == 'string') {
        pk = decodeBase64(pk);
    }
    return sodium.crypto_sign_open(signed, pk);
}

export function decodeBase64(pk) {
    return sodium.from_base64(pk, sodium.base64_variants.ORIGINAL);
}

export function genBoxKeyPair() {
    const pair = sodium.crypto_box_keypair();
    const sk = pair.privateKey;
    const pk = pair.publicKey;
    return [sk, pk];
}

export function genSecretKey() {
    return sodium.crypto_secretbox_keygen();
}

export function seal(unsigned, theirPk, ourSk) {
    const nonce = Uint8Array.from(Array(24).fill(0));
    return sodium.crypto_box_easy(unsigned, nonce, theirPk, ourSk);
}

function makeOnce(value) {
    var byteArray = Array(24).fill(0);

    for (var index = 0; index < byteArray.length && value > 0; index++) {
        var byte = value & 0xff;
        byteArray[index] = byte;
        value = (value - byte) / 256;
    }

    return Uint8Array.from(byteArray);
};

export function encrypt(unsigned, nonce, key) {
    return sodium.crypto_secretbox_easy(unsigned, makeOnce(nonce), key);
}

export function decrypt(signed, nonce, key) {
    return sodium.crypto_secretbox_open_easy(signed, makeOnce(nonce), key);
}

// option 读写: 会话敏感项走 sessionStorage(仅当前标签页), 其余走 localStorage
function setOptionValue(name, value) {
    value = value == null ? '' : String(value);
    if (SESSION_KEYS.includes(name)) {
        sessionSet(name, value);
        try {
            localStorage.removeItem(name);
        } catch (e) {
        }
    } else {
        localStorage.setItem(name, value);
    }
}

function getOptionValue(name) {
    if (SESSION_KEYS.includes(name)) return sessionGet(name);
    return localStorage.getItem(name);
}

window.setByName = (name, value) => {
    myconsole('setByName', name, value);
    switch (name) {
        case 'remote_id':
            setOptionValue('remote-id', value);
            break;
        case 'connect':
            newConn();
            startConn(value);
            break;
        case 'connect_file_transfer':
            // 文件传输模式: 走独立连接, 不切换当前远程桌面画面
            newConn();
            startFileTransferConn(value);
            break;
        case 'login':
            value = JSON.parse(value);
            curConn.setRemember(value.remember == 'true');
            curConn.login(value.password);
            break;
        case 'close':
            close();
            break;
        case 'refresh':
            curConn.refresh();
            break;
        case 'reconnect':
            curConn.reconnect();
            break;
        case 'toggle_option':
            curConn.toggleOption(value);
            break;
        case 'image_quality':
            curConn.setImageQuality(value);
            break;
        case 'lock_screen':
            curConn.lockScreen();
            break;
        case 'ctrl_alt_del':
            curConn.ctrlAltDel();
            break;
        case 'switch_display':
            curConn.switchDisplay(value);
            break;
        case 'remove':
            deletePeer(value);
            break;
        // ===== 文件传输 =====
        case 'read_remote_dir':
            curConn?.readRemoteDir(value);
            break;
        case 'read_dir_recursive':
            curConn?.readDirRecursive(value);
            break;
        case 'create_dir':
            curConn?.createDir(value);
            break;
        case 'remove_file':
            curConn?.removeFile(value);
            break;
        case 'remove_all_empty_dirs':
            curConn?.removeAllEmptyDirs(value);
            break;
        case 'send_files':
            curConn?.sendFiles(value);
            break;
        case 'cancel_job':
            curConn?.cancelJob(value);
            break;
        case 'set_confirm_override_file':
            curConn?.confirmOverrideFile(value);
            break;
        case 'chat_client_mode':
            curConn?.sendChat(String(value == null ? '' : value));
            break;
        case 'chat_server_mode':
            try {
                const c = JSON.parse(value);
                curConn?.sendChat(c.text || '');
            } catch (e) {
                console.error(e);
            }
            break;
        case 'input_key':
            value = JSON.parse(value);
            curConn.inputKey(value.name, value.down == 'true', value.press == 'true', value.alt == 'true', value.ctrl == 'true', value.shift == 'true', value.command == 'true');
            break;
        case 'input_string':
            curConn.inputString(value);
            break;
        case 'send_mouse':
            let mask = 0;
            value = JSON.parse(value);
            switch (value.type) {
                case 'down':
                    mask = 1;
                    break;
                case 'up':
                    mask = 2;
                    break;
                case 'wheel':
                    mask = 3;
                    break;
            }
            switch (value.buttons) {
                case 'left':
                    mask |= 1 << 3;
                    break;
                case 'right':
                    mask |= 2 << 3;
                    break;
                case 'wheel':
                    mask |= 4 << 3;
            }
            curConn.inputMouse(mask, parseInt(value.x || '0'), parseInt(value.y || '0'), value.alt == 'true', value.ctrl == 'true', value.shift == 'true', value.command == 'true');
            break;
        case 'option':
            value = JSON.parse(value);
            setOptionValue(value.name, value.value);
            if (value.name === 'access_token') {
                if (value.value) {
                    getServerConf(value.value);
                } else {
                    // 登出或 token 失效: 断开连接并清空本标签页的会话数据(地址簿/凭据/服务器配置)
                    close();
                    clearSessionCache();
                }
                updateLoginBanner();
            }
            break;
        case 'peer_option':
            value = JSON.parse(value);
            curConn.setOption(value.name, value.value);
            break;
        case 'input_os_password':
            curConn.inputOsPassword(value);
            break;
        default:
            break;
    }
}

window.getByName = (name, arg) => {
    let v = _getByName(name, arg);
    myconsole('getByName', name, arg, v);
    if (typeof v == 'string' || v instanceof String) return v;
    if (v == undefined || v == null) return '';
    return JSON.stringify(v);
}

// 主页设备列表: 未登录时只返回当前标签页通过分享链接获得授权的设备
function getPeersForDart() {
    const loggedIn = isLoggedIn();
    const shareId = getSharePeerId();
    const peers = [];
    for (const [id, value] of Object.entries(getPeers())) {
        if (!id) continue;
        if (!loggedIn && !(value && value._share && id === shareId)) continue;
        const tm = value['tm'];
        const info = value['info'];
        if (!tm || !info) continue;
        peers.push([tm, id, info]);
    }
    return peers.sort().reverse().map(x => x.slice(1));
}

function _getByName(name, arg) {
    switch (name) {
        case 'peers':
            return getPeersForDart();
        case 'remote_id':
            return sessionGet('remote-id');
        case 'remember':
            return curConn?.getRemember();
        case 'toggle_option':
            return curConn?.getOption(arg) || false;
        case 'option':
            const v = getOptionValue(arg);
            if (arg === 'access_token' && v) {
                getServerConf(v);
            }
            return v;
        case 'image_quality':
            return curConn?.getImageQuality();
        case 'translate':
            arg = JSON.parse(arg);
            return translate(arg.locale, arg.text);
        case 'peer_option':
            // Dart 侧用 "值非空" 判断开关是否打开, 因此 false 必须返回空串,
            // 否则 JSON.stringify(false) 会得到 "false" 被当成真
            const pv = curConn?.getOption(arg);
            if (pv === false || pv === undefined || pv === null) return '';
            return pv;
        case 'test_if_valid_server':
            // Dart 用它校验用户填写的服务器地址; 返回空串表示不合法
            return isValidServer(arg) ? String(arg) : '';
        case 'version':
            return version;
        // ===== 文件传输 / 多客户端 =====
        case 'get_home_dir':
            return getHomeDir();
        case 'read_local_dir_sync':
            return readLocalDirSync(arg);
        case 'clients_state':
            return getClientsState();
        case 'connect_statue':
            return getConnectStatue();
        case 'check_clients_length':
            return checkClientsLength(arg);
        case 'server_id':
            return getServerId();
        case 'uuid':
            return getUuid();
    }
    return '';
}

// 服务器地址合法性: 允许 host、host:port、以及带 ws/wss/http/https 前缀的写法
function isValidServer(v) {
    if (!v) return false;
    let s = String(v).trim();
    if (!s) return false;
    s = s.replace(/^(wss?|https?):\/\//i, '');
    s = s.replace(/\/+$/, '');
    return /^[A-Za-z0-9._\-]+(:\d{1,5})?$/.test(s);
}

let opusWorker = new Worker("./libopus.js");
let pcmPlayer;

export function initAudio(channels, sampleRate) {
    pcmPlayer = newAudioPlayer(channels, sampleRate);
    opusWorker.postMessage({channels, sampleRate});
}

export function playAudio(packet) {
    opusWorker.postMessage(packet, [packet.buffer]);
}

window.init = async () => {
    if (yuvWorker) {
        yuvWorker.onmessage = (e) => {
            onRgba(e.data);
        }
    }
    opusWorker.onmessage = (e) => {
        pcmPlayer.feed(e.data);
    }
    loadVp9(() => {
    });
    await initZstd();
    console.log('init done');
}

// peers 缓存: 存在 sessionStorage(仅当前标签页), 只在内容变化时重新解析,
// 避免每次读写选项都做一次全量 JSON.parse/stringify
let peersRaw = null;
let peersCache = {};

export function getPeers() {
    let raw = null;
    try {
        raw = sessionStorage.getItem('peers');
    } catch (e) {
        return peersCache;
    }
    if (raw !== peersRaw) {
        peersRaw = raw;
        try {
            peersCache = JSON.parse(raw) || {};
        } catch (e) {
            peersCache = {};
        }
    }
    return peersCache;
}

let peersFlushScheduled = false;

function flushPeers() {
    peersFlushScheduled = false;
    try {
        const raw = JSON.stringify(peersCache);
        sessionStorage.setItem('peers', raw);
        peersRaw = raw;
    } catch (e) {
        console.error('save peers failed', e);
    }
}

// 合并写入单个 peer 的选项, 并把 localStorage 写盘合并到当前微任务之后,
// 这样连续 setOption 只会序列化一次
export function savePeer(id, options) {
    if (!id || !options) return;
    const peers = getPeers();
    // 原地合并, 保持 peers[id] 对象引用不变(Connection._options 指向它)
    if (peers[id]) {
        Object.assign(peers[id], options);
    } else {
        peers[id] = Object.assign({}, options);
    }
    if (!peersFlushScheduled) {
        peersFlushScheduled = true;
        Promise.resolve().then(flushPeers);
    }
}

export function deletePeer(id) {
    const peers = getPeers();
    if (!(id in peers)) return;
    delete peers[id];
    flushPeers();
    if (id === getSharePeerId()) {
        dropShareGrant();
    }
}

// 未登录(且非分享访客)时, 在页面底部显示非阻塞的登录提示条。
// Flutter 首页阶段没有 onGlobalEvent 回调, 无法用 msgbox 弹窗, 因此用 DOM 提示。
let loginBanner = null;

function updateLoginBanner() {
    const kv = (window._gwen && window._gwen.kv) || {};
    const shouldShow = !isLoggedIn() && !getSharePeerId() && !kv.share_token;
    if (!document.body) {
        if (shouldShow) document.addEventListener('DOMContentLoaded', updateLoginBanner, {once: true});
        return;
    }
    if (!loginBanner) {
        loginBanner = document.createElement('div');
        loginBanner.id = 'wc-login-banner';
        loginBanner.textContent = '请先登录后使用：点击右上角 ⋮ 菜单 → Login  /  Please login first (⋮ → Login)';
        loginBanner.style.cssText = [
            'position:fixed', 'left:50%', 'bottom:24px', 'transform:translateX(-50%)',
            'z-index:2147483000', 'pointer-events:none', 'user-select:none',
            'max-width:92vw', 'padding:10px 18px', 'border-radius:999px',
            'background:rgba(17,24,39,0.92)', 'color:#fff', 'font:14px/1.4 system-ui,-apple-system,"Segoe UI",sans-serif',
            'box-shadow:0 4px 16px rgba(0,0,0,0.25)', 'text-align:center', 'white-space:nowrap',
            'overflow:hidden', 'text-overflow:ellipsis',
        ].join(';');
        document.body.appendChild(loginBanner);
    }
    loginBanner.style.display = shouldShow ? 'block' : 'none';
}

window.addEventListener('wc-auth-changed', updateLoginBanner);
updateLoginBanner();

// 浏览器侧下载: 由 Dart 侧收到的文件分块触发
export function saveFile(name, chunks) {
    try {
        const blob = new Blob(chunks || [], {type: 'application/octet-stream'});
        const url = URL.createObjectURL(blob);
        const a = document.createElement('a');
        a.href = url;
        a.download = name || 'download';
        a.style.display = 'none';
        document.body.appendChild(a);
        a.click();
        setTimeout(() => {
            try {
                document.body.removeChild(a);
            } catch (e) {
            }
            URL.revokeObjectURL(url);
        }, 1000);
    } catch (e) {
        console.error('saveFile failed', e);
        msgbox('error', 'Download Error', String(e));
    }
}

function randomHex(len) {
    const bytes = new Uint8Array(Math.ceil(len / 2));
    const c = window.crypto || window.msCrypto;
    if (c && c.getRandomValues) {
        c.getRandomValues(bytes);
    } else {
        for (let i = 0; i < bytes.length; i++) bytes[i] = Math.floor(Math.random() * 256);
    }
    let s = '';
    for (let i = 0; i < bytes.length; i++) s += bytes[i].toString(16).padStart(2, '0');
    return s.slice(0, len);
}

// 浏览器设备标识: 供 Dart 侧登录时作为 uuid / id 上报, 让后端登录日志能区分设备
export function getUuid() {
    let v = localStorage.getItem('wc-uuid');
    if (!v) {
        v = randomHex(32);
        localStorage.setItem('wc-uuid', v);
    }
    return v;
}

export function getServerId() {
    let v = localStorage.getItem('wc-server-id');
    if (!v) {
        v = String((parseInt(randomHex(8), 16) % 900000000) + 100000000);
        localStorage.setItem('wc-server-id', v);
    }
    return v;
}

function newAudioPlayer(channels, sampleRate) {
    return new PCMPlayer({
        channels,
        sampleRate,
        flushingTime: 2000
    });
}

export function copyToClipboard(text) {
    if (window.clipboardData && window.clipboardData.setData) {
        // Internet Explorer-specific code path to prevent textarea being shown while dialog is visible.
        return window.clipboardData.setData("Text", text);

    } else if (document.queryCommandSupported && document.queryCommandSupported("copy")) {
        var textarea = document.createElement("textarea");
        textarea.textContent = text;
        textarea.style.position = "fixed";  // Prevent scrolling to bottom of page in Microsoft Edge.
        document.body.appendChild(textarea);
        textarea.select();
        try {
            return document.execCommand("copy");  // Security exception may be thrown by some browsers.
        } catch (ex) {
            console.warn("Copy to clipboard failed.", ex);
            // return prompt("Copy to clipboard: Ctrl+C, Enter", text);
        } finally {
            document.body.removeChild(textarea);
        }
    }
}