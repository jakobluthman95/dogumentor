import { createApp, defineComponent, h, nextTick, Suspense } from "vue";
import { applyPlugins, createNuxtApp } from "#app/nuxt";
import "#build/fetch";
import "#build/global-polyfills.mjs";
import "#build/css";
import plugins from "#build/plugins";
import { describe, propsState, withTypes } from "virtual:dgm-adapter-vue";

const skip = new Set(["length", "name", "prototype", "arguments", "caller"]);

function tolerant(plugin, report) {
  const run = typeof plugin === "function" ? plugin : null;
  if (!run) return plugin;
  const wrapped = async function (app) {
    try {
      return await run.call(this, app);
    } catch (e) {
      report("error", new Error(`The app's plugin ${plugin._name || plugin.meta?.name || "(unnamed)"} failed: ${e?.message || e}`));
    }
  };
  for (const key of Object.getOwnPropertyNames(plugin)) {
    if (!skip.has(key)) Object.defineProperty(wrapped, key, Object.getOwnPropertyDescriptor(plugin, key));
  }
  return wrapped;
}

export async function mount(el, Comp, setup, report, hints) {
  const schema = withTypes(describe(Comp), hints, false);
  const { props, listeners, setProps } = propsState(schema, report, setup.props);
  let nuxt;
  const Root = defineComponent({
    name: "DogumentorPreview",
    setup: () => () =>
      h(Suspense, { onResolve: () => nuxt?.callHook("app:suspense:resolve") }, { default: () => h(Comp, { ...listeners, ...props }) }),
  });
  const vueApp = createApp(Root);
  nuxt = createNuxtApp({ vueApp });
  vueApp.config.errorHandler = (e) => report("error", e);
  vueApp.config.warnHandler = () => {};
  nuxt.hook("app:error", (e) => report("error", e));
  try {
    await applyPlugins(nuxt, plugins.map((p) => tolerant(p, report)));
  } catch (e) {
    report("error", e);
  }
  await setup.vue(vueApp);
  await nuxt.hooks.callHook("app:created", vueApp);
  await nuxt.hooks.callHook("app:beforeMount", vueApp);
  vueApp.mount(el);
  await nuxt.hooks.callHook("app:mounted", vueApp);
  await nextTick();
  return { schema, setProps, unmount: () => vueApp.unmount() };
}

