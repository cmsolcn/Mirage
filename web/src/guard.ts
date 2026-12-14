// 全局未保存守卫（O3）：配置页存在未保存修改时，App 的 tab 切换先弹确认。
import { createSignal } from "solid-js";

const [unsaved, setUnsaved] = createSignal(false);

export { unsaved, setUnsaved };
