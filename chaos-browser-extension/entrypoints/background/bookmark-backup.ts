// 浏览器书签扁平化备份；async + await 避免 MV3 service worker 提前被杀。
// 按设备（deviceId）全量上报：后端同设备先删后插，避免删除/重建的书签残留为僵尸数据。
import {action} from "@/utils/request";

const DEVICE_ID_KEY = "chaos:deviceId";

/** 读取本设备持久 deviceId；首次调用生成并写入 storage.local，跨浏览器/Profile 天然隔离。 */
async function getDeviceId(): Promise<string> {
    const stored = await browser.storage.local.get(DEVICE_ID_KEY);
    const existing = (stored as Record<string, string | undefined>)[DEVICE_ID_KEY];
    if (existing) return existing;
    const id = crypto.randomUUID();
    await browser.storage.local.set({[DEVICE_ID_KEY]: id});
    return id;
}

interface BookmarkNode {
    id: string;
    parentId?: string;
    title?: string;
    url?: string;
    dateAdded?: number;
    index?: number;
    children?: BookmarkNode[];
}

function flatten(nodes: BookmarkNode[], parentId: string | null, out: any[]): any[] {
    for (const n of nodes || []) {
        out.push({
            id: n.id,
            parentId: parentId ?? "",
            title: n.title || "",
            url: n.url || "",
            isFolder: !n.url,
            sortIndex: n.index ?? 0,
            dateAdded: n.dateAdded ?? 0,
        });
        if (n.children && n.children.length) {
            flatten(n.children, n.id, out);
        }
    }
    return out;
}

const saveBookmarks = async () => {
    try {
        const device = await getDeviceId();
        const tree = await browser.bookmarks.getTree();
        const flat: any[] = [];
        flatten(tree, null, flat);

        // 必须一次性全量发送：后端按设备「先删后插」做全量替换，分批会被后面的批次覆盖。
        await action("proxy", "bookmarks/save", flat, {device});
    } catch (err) {
        console.error("saveBookmarks failed.", err);
        throw err;
    }
};

export {
    getDeviceId,
    saveBookmarks,
};
