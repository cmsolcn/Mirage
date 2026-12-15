import { createSignal } from "solid-js";
import { ApiError, authAPI } from "../api";
import { Icon, Input } from "../components/ui";
import { t } from "../i18n";

/** Login 是 P6 鉴权开启时的登录表单（design §16.10）。 */
export default function Login(props: { onLoggedIn: (user: string) => void }) {
  const [username, setUsername] = createSignal("");
  const [password, setPassword] = createSignal("");
  const [totp, setTotp] = createSignal("");
  const [error, setError] = createSignal("");
  const [submitting, setSubmitting] = createSignal(false);

  const submit = (event: Event) => {
    event.preventDefault();
    if (submitting()) return;
    setError("");
    setSubmitting(true);
    authAPI
      .login(username().trim(), password(), totp().trim())
      .then((session) => props.onLoggedIn(session.user))
      .catch((e: unknown) => {
        if (e instanceof ApiError && e.status === 429) setError(t("login.throttled"));
        else if (e instanceof ApiError && e.status === 401) setError(t("login.failed"));
        else setError(String(e));
      })
      .finally(() => setSubmitting(false));
  };

  return (
    <div class="login-shell">
      <form class="login-card" onSubmit={submit}>
        <div class="login-brand">
          <span class="brand-mark" aria-hidden="true">M</span>
          <span class="login-brand-name">Mirage</span>
        </div>
        <div class="login-heading">
          <h1 class="login-title">{t("login.title")}</h1>
          <p class="login-sub">{t("login.subtitle")}</p>
        </div>
        <label class="login-field">
          <span>{t("login.username")}</span>
          <Input
            icon="users"
            autocomplete="username"
            value={username()}
            ariaLabel={t("login.username")}
            onInput={setUsername}
            required
          />
        </label>
        <label class="login-field">
          <span>{t("login.password")}</span>
          <Input
            icon="lock"
            type="password"
            autocomplete="current-password"
            value={password()}
            ariaLabel={t("login.password")}
            onInput={setPassword}
            required
          />
        </label>
        <label class="login-field">
          <span>{t("login.totp")}</span>
          <Input
            icon="key"
            inputmode="numeric"
            autocomplete="one-time-code"
            value={totp()}
            ariaLabel={t("login.totp")}
            onInput={setTotp}
          />
        </label>
        {error() && (
          <div class="login-error" role="alert">
            {error()}
          </div>
        )}
        <button class="btn btn-brand login-submit" type="submit" disabled={submitting()}>
          <Icon name="login" />
          {submitting() ? t("login.submitting") : t("login.submit")}
        </button>
      </form>
    </div>
  );
}
