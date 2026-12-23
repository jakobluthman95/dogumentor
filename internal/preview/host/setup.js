function makeSetup({ i18n, pinia, user }) {
  const own = user.default && typeof user.default === "object" ? { ...user.default, ...user } : user;
  return {
    container: own.container || "",
    props: own.props || {},
    wrap: own.wrap || null,
    setTheme: typeof own.setTheme === "function" ? own.setTheme : null,
    async vue(app) {
      if (i18n) {
        let messages = {};
        if (i18n.messages) {
          let m = i18n.messages.default ?? i18n.messages;
          if (typeof m === "function") m = await m(i18n.locale);
          messages = { [i18n.locale]: m };
        }
        app.use(
          i18n.createI18n({
            legacy: false,
            globalInjection: true,
            locale: i18n.locale,
            fallbackLocale: i18n.locale,
            messages,
            missingWarn: false,
            fallbackWarn: false,
          }),
        );
      }
      if (pinia) app.use(pinia());
      if (typeof own.install === "function") await own.install(app);
    },
  };
}
