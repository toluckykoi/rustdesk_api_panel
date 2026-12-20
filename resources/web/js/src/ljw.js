window._gwen = {}
window._gwen.kv = {}
const apiserver = localStorage.getItem('api-server')

// 会话级敏感数据只存 sessionStorage: 仅在当前标签页有效, 关闭标签页即销毁;
// 旧版本写在 localStorage 里的同类数据在启动时清理, 防止未登录页面复用残留凭据
export const SESSION_KEYS = [
    'access_token', 'user_info', 'peers',
    'custom-rendezvous-server', 'key', 'relay-server', 'rendezvous-server',
    'remote-id', 'id', 'password',
]
const SHARE_GRANT_KEY = 'wc-share-grant'
const SHARE_PEER_KEY = 'wc-share-peer-id'

export function sessionGet(key) {
    try {
        return sessionStorage.getItem(key) || ''
    } catch (e) {
        return ''
    }
}

export function sessionSet(key, value) {
    try {
        sessionStorage.setItem(key, value == null ? '' : String(value))
    } catch (e) {
    }
}

export function sessionRemove(key) {
    try {
        sessionStorage.removeItem(key)
    } catch (e) {
    }
}

// 清理旧版本遗留在 localStorage 的会话数据
function purgeLegacyStorage() {
    SESSION_KEYS.forEach(k => {
        try {
            localStorage.removeItem(k)
        } catch (e) {
        }
    })
}
purgeLegacyStorage()

export function isLoggedIn() {
    return !!sessionGet('access_token')
}

// 通知 UI 层刷新登录状态(如顶部登录提示)
export function notifyAuthChanged() {
    try {
        window.dispatchEvent(new Event('wc-auth-changed'))
    } catch (e) {
    }
}

export function getSharePeerId() {
    return sessionGet(SHARE_PEER_KEY)
}

// 是否允许连接该设备: 已登录, 或当前标签页持有该设备的分享授权
export function isAuthorizedPeer(id) {
    return isLoggedIn() || (!!id && id === getSharePeerId())
}

// 清空当前标签页的登录会话(登出/token 失效时调用); 分享访客授权独立保留
export function clearSessionCache() {
    const grantRaw = sessionGet(SHARE_GRANT_KEY)
    SESSION_KEYS.forEach(sessionRemove)
    if (grantRaw) {
        try {
            applyShareGrant(JSON.parse(grantRaw))
        } catch (e) {
            sessionRemove(SHARE_GRANT_KEY)
        }
    }
    notifyAuthChanged()
}

export function dropShareGrant() {
    sessionRemove(SHARE_GRANT_KEY)
    sessionRemove(SHARE_PEER_KEY)
    notifyAuthChanged()
}

function stringToUint8Array(str) {
    var arr = [];
    for (var i = 0, j = str.length; i < j; ++i) {
        arr.push(str.charCodeAt(i));
    }

    var tmpUint8Array = new Uint8Array(arr);
    return tmpUint8Array
}

function getQueryVariable() {
    const query = window.location.hash.substring(3);
    const vars = query.split("&");
    for (var i = 0; i < vars.length; i++) {
        var pair = vars[i].split("=");
        window._gwen.kv[pair[0]] = pair[1]
    }
}

getQueryVariable()

const id = window._gwen.kv.id || ''
if (id) {
    sessionSet('remote-id', id)
}

// 分享访客授权: 仅作用于当前标签页, 写入 sessionStorage
function applyShareGrant(grant) {
    if (!grant || !grant.peer || !grant.peer.info) return
    sessionSet('custom-rendezvous-server', grant.id_server)
    sessionSet('key', grant.key)
    const peer = grant.peer
    sessionSet('remote-id', peer.info.id)
    sessionSet(SHARE_PEER_KEY, peer.info.id)
    peer._share = 1
    let oldPeers = {}
    try {
        oldPeers = JSON.parse(sessionGet('peers')) || {}
    } catch (e) {
        oldPeers = {}
    }
    oldPeers[peer.info.id] = peer
    sessionSet('peers', JSON.stringify(oldPeers))
    notifyAuthChanged()
}

const share_token = window._gwen.kv.share_token || ''
if (share_token) {
    fetch(apiserver + "/api/shared-peer", {
        method: 'POST',
        headers: {
            'Content-Type': 'application/json',
        },
        body: JSON.stringify({share_token})
    }).then(res => res.json()).then(res => {
        if (res.code === 0 && res.data && res.data.peer && res.data.peer.info) {
            const peer = res.data.peer
            if (peer.tmppwd) {
                peer.tmppwd = stringToUint8Array(window.atob(peer.tmppwd)).toString()
            }
            const grant = {id_server: res.data.id_server, key: res.data.key, peer}
            sessionSet(SHARE_GRANT_KEY, JSON.stringify(grant))
            applyShareGrant(grant)
        }
    }).catch(_ => {
    })
}

let fetching = false
export function getServerConf(token) {
    if (!token || fetching) {
        return
    }
    fetching = true
    fetch(apiserver + "/api/server-config", {
        method: 'POST',
        headers: {
            'Content-Type': 'application/json',
            'Authorization': 'Bearer ' + token
        }
    }).then(res => res.json()).then(res => {
        fetching = false
        if (res.code !== 0 || !res.data) {
            return
        }
        if (!sessionGet('custom-rendezvous-server') || !sessionGet('key')) {
            sessionSet('custom-rendezvous-server', res.data.id_server)
            sessionSet('key', res.data.key)
        }
        if (res.data.peers) {
            let oldPeers = {}
            try {
                oldPeers = JSON.parse(sessionGet('peers')) || {}
            } catch (e) {
                oldPeers = {}
            }
            const serverPeers = res.data.peers
            let needUpdate = false
            Object.keys(serverPeers).forEach(k => {
                if (!oldPeers[k]) {
                    oldPeers[k] = serverPeers[k]
                    needUpdate = true
                } else {
                    oldPeers[k].info = serverPeers[k].info
                }
                oldPeers[k]._srv = 1
                if (oldPeers[k].info && oldPeers[k].info.hash && !oldPeers[k].password) {
                    let p1 = window.atob(oldPeers[k].info.hash)
                    const pwd = stringToUint8Array(p1)
                    oldPeers[k].password = pwd.toString()
                    oldPeers[k].remember = true
                }
            })
            // 地址簿中已删除的设备, 同步时从本地缓存移除
            Object.keys(oldPeers).forEach(k => {
                if (oldPeers[k] && oldPeers[k]._srv && !serverPeers[k]) {
                    delete oldPeers[k]
                }
            })
            sessionSet('peers', JSON.stringify(oldPeers))
            if (needUpdate) {
                window.location.reload()
            }
        }
    }).catch(_ => {
        fetching = false
    })
}
