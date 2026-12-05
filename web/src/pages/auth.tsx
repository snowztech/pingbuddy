import { useState, type FormEvent } from "react";
import { Button, Field, Input } from "@snowztech/ui";
import { api } from "../api";

type Step = "sign-in" | "forgot" | "code";

const titles: Record<Step | "setup", [string, string]> = {
  setup: ["Welcome to PingBuddy", "Create the account you'll sign in with. You only do this once."],
  "sign-in": ["Sign in to PingBuddy", "Your monitors are waiting."],
  forgot: ["Reset your password", "We'll send a code to your email."],
  code: ["Enter your code", "Check your email. No email set up? The code is in PingBuddy's log."],
};

export function AuthPage({ setup, onDone }: { setup: boolean; onDone: (email: string) => void }) {
  const [step, setStep] = useState<Step>("sign-in");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [code, setCode] = useState("");
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);

  function go(next: Step) {
    setStep(next);
    setError(undefined);
    setPassword("");
    setCode("");
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(undefined);
    try {
      if (step === "forgot") {
        await api("POST", "/password-reset", { email });
        go("code");
      } else if (step === "code") {
        const me = await api<{ email: string }>("POST", "/password-reset/confirm", { code, password });
        onDone(me.email);
      } else {
        await api("POST", setup ? "/setup" : "/login", setup ? { email, password, code } : { email, password });
        onDone(email.trim().toLowerCase());
      }
    } catch (err) {
      setError((err as Error).message);
    }
    setBusy(false);
  }

  const [title, text] = titles[setup ? "setup" : step];
  const newPassword = setup || step === "code";
  const label = setup ? "Create account" : { "sign-in": "Sign in", forgot: "Send code", code: "Set password" }[step];

  return (
    <main className="pb-auth">
      <form className="pb-auth-card" onSubmit={submit}>
        <img src="/logo-dark.svg" alt="" className="pb-auth-logo pb-only-dark" />
        <img src="/logo-light.svg" alt="" className="pb-auth-logo pb-only-light" />
        <h1>{title}</h1>
        <p className="pb-muted">{text}</p>
        {setup && (
          <Field label="Setup code" htmlFor="code" hint="PingBuddy wrote it to its log when it started.">
            <Input id="code" className="pb-mono" value={code} onChange={(e) => setCode(e.target.value)} placeholder="ABCDE-FGHIJ" autoComplete="off" spellCheck={false} required autoFocus />
          </Field>
        )}
        {step === "code" ? (
          <Field label="Code" htmlFor="code">
            <Input id="code" className="pb-mono" value={code} onChange={(e) => setCode(e.target.value)} placeholder="ABCDE-FGHIJ" autoComplete="one-time-code" spellCheck={false} required autoFocus />
          </Field>
        ) : (
          <Field label="Email" htmlFor="email">
            <Input id="email" type="email" autoComplete="email" value={email} onChange={(e) => setEmail(e.target.value)} required autoFocus={!setup} />
          </Field>
        )}
        {step !== "forgot" && (
          <Field label={step === "code" ? "New password" : "Password"} htmlFor="password" hint={newPassword ? "At least 8 characters." : undefined}>
            <Input
              id="password"
              type="password"
              autoComplete={newPassword ? "new-password" : "current-password"}
              minLength={newPassword ? 8 : undefined}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              required
            />
          </Field>
        )}
        {error && <p className="pb-form-error" role="alert">{error}</p>}
        <Button variant="primary" size="lg" type="submit" disabled={busy}>
          {busy ? "One moment…" : label}
        </Button>
        {!setup && (
          <div className="pb-auth-foot">
            {step === "sign-in" && <button type="button" onClick={() => go("forgot")}>Forgot password?</button>}
            {step === "code" && <button type="button" onClick={() => go("forgot")}>Send a new code</button>}
            {step !== "sign-in" && <button type="button" onClick={() => go("sign-in")}>Back to sign in</button>}
          </div>
        )}
      </form>
    </main>
  );
}
