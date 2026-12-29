import { useEffect, useState } from "react";
import { MdDarkMode, MdLightMode } from "react-icons/md";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import Analyze from "./Analyze";
import { useFile } from "../contexts/FileContext";
import { desktop, showError } from "../desktop";
import { resources } from "../locales/resources";
import "./Desktop.css";

function parseServers(value) {
  return value.split(/[\r\n,]+/).map(server => server.trim()).filter(Boolean);
}

export default function Desktop() {
  const { t, i18n } = useTranslation();
  const [dark, setDark] = useState(() => window.matchMedia("(prefers-color-scheme: dark)").matches);
  const { jsonData, setJsonData } = useFile();
  const [tab, setTab] = useState("benchmark");
  const [source, setSource] = useState("manual");
  const [servers, setServers] = useState("");
  const [file, setFile] = useState("");
  const [cfg, setCfg] = useState(null);
  const [progress, setProgress] = useState(null);
  const [running, setRunning] = useState(false);
  const [dialog, setDialog] = useState(false);
  const [loadingServers, setLoadingServers] = useState(false);
  const [starting, setStarting] = useState(false);
  const initialized = cfg !== null;

  useEffect(() => {
    const preference = window.matchMedia("(prefers-color-scheme: dark)");
    const update = event => setDark(event.matches);
    preference.addEventListener("change", update);
    return () => preference.removeEventListener("change", update);
  }, []);

  useEffect(() => {
    document.documentElement.classList.toggle("dark", dark);
  }, [dark]);

  useEffect(() => {
    let active = true;
    async function initialize() {
      const [defaults, result] = await Promise.all([desktop("Defaults"), desktop("Result")]);
      if (!active) return;
      if (result) {
        setJsonData(JSON.parse(result));
        setTab("analysis");
      }
      setCfg(defaults);
    }
    initialize().catch(error => active && toast.error(showError(error)));
    return () => { active = false; };
  }, [setJsonData]);

  useEffect(() => {
    if (!initialized) return;
    // Acknowledge startup after React commits the initial desktop view.
    desktop("Ready").catch(error => toast.error(showError(error)));
  }, [initialized]);

  useEffect(() => {
    if (!running) return;
    let active = true;
    let timer;
    async function poll() {
      try {
        const next = await desktop("Progress");
        if (!active) return;
        setProgress(next);
        if (next.status === "running" || next.status === "cancelling") {
          timer = setTimeout(poll, 350);
          return;
        }
        if (next.status === "completed") {
          const result = await desktop("Result");
          if (!active) return;
          setJsonData(JSON.parse(result));
          setTab("analysis");
        }
        setRunning(false);
      } catch (error) {
        if (active) {
          toast.error(showError(error));
          timer = setTimeout(poll, 1000);
        }
      }
    }
    poll();
    return () => { active = false; clearTimeout(timer); };
  }, [running, setJsonData]);

  async function start(event) {
    event.preventDefault();
    const manual = parseServers(servers);
    if ((source === "manual" && !manual.length) || (source === "file" && !file)) {
      toast.error(t("desktop.select_servers"));
      return;
    }
    setStarting(true);
    try {
      await desktop("Start", {
        ...cfg,
        Servers: source === "manual" ? manual : [],
        ServersDataPath: source === "file" ? file : "",
      });
      setProgress(null);
      setRunning(true);
    } catch (error) {
      toast.error(showError(error));
    } finally {
      setStarting(false);
    }
  }

  async function addBuiltinServers() {
    setLoadingServers(true);
    try {
      const builtin = await desktop("BuiltinServers");
      setServers(value => {
        const existing = new Set(parseServers(value));
        const additions = [...new Set(builtin)].filter(server => !existing.has(server));
        if (!additions.length) return value;
        return [value.trimEnd(), ...additions].filter(Boolean).join("\n");
      });
    } catch (error) {
      toast.error(showError(error));
    } finally {
      setLoadingServers(false);
    }
  }

  async function useDialog(method, onResult) {
    setDialog(true);
    try {
      const result = await desktop(method);
      if (result) onResult?.(result);
    } catch (error) {
      toast.error(showError(error));
    } finally {
      setDialog(false);
    }
  }

  const displayedProgress = starting ? null : progress;
  const items = displayedProgress?.servers?.filter(entry => entry.server) || [];
  const finished = items.filter(entry => entry.status === "completed" || entry.status === "failed").length;
  const progressPercent = items.length ? 100 * finished / items.length : 0;
  const busy = starting || running || dialog || loadingServers;
  const useBuiltinDomains = cfg?.DomainsDataPath === "@sampleDomains@";
  const setOption = (key, value) => setCfg(previous => ({ ...previous, [key]: value }));

  return (
    <div className="desktop-shell">
      <header className="desktop-toolbar">
        <span className="desktop-title">
          <img src="/dns-benchmarkgo.svg" width={32} height={32} alt="" />
          DNS Benchmark
        </span>
        <nav aria-label="DNS Benchmark">
          <button type="button" aria-current={tab === "benchmark" ? "page" : undefined} onClick={() => setTab("benchmark")}>
            {t("desktop.benchmark")}
          </button>
          <button type="button" aria-current={tab === "analysis" ? "page" : undefined} disabled={!jsonData} onClick={() => setTab("analysis")}>
            {t("desktop.analysis")}
          </button>
        </nav>
        <div className="desktop-tools">
          <button type="button" disabled={!initialized || busy} onClick={() => useDialog("Import", result => {
            setJsonData(JSON.parse(result));
            setTab("analysis");
          })}>{t("desktop.open")}</button>
          <button type="button" disabled={dialog || !jsonData} onClick={() => useDialog("Save")}>{t("desktop.save")}</button>
          <select aria-label={t("tip.language")} value={i18n.resolvedLanguage ?? "en"} onChange={event => i18n.changeLanguage(event.target.value)}>
            {Object.entries(resources).map(([key, resource]) => <option key={key} value={key}>{resource.name}</option>)}
          </select>
          <button type="button" className="desktop-theme" aria-label={t("tip.theme")} title={t("tip.theme")}
            aria-pressed={dark} onClick={() => setDark(value => !value)}>
            {dark ? <MdLightMode /> : <MdDarkMode />}
          </button>
        </div>
      </header>
      {tab === "analysis" ? <Analyze appearance={dark ? "dark" : "light"} /> : cfg && (
        <main className="desktop-workspace">
          <form onSubmit={start} className="desktop-configuration" aria-label={t("desktop.benchmark")}>
            <fieldset disabled={busy}>
              <label className="desktop-field">
                {t("desktop.source")}
                <select value={source} onChange={event => setSource(event.target.value)}>
                  {["manual", "file"].map(key => <option key={key} value={key}>{t(`desktop.${key}`)}</option>)}
                </select>
              </label>
              {source === "manual" && (
                <div className="desktop-field">
                  <div className="desktop-file desktop-server-actions">
                    <label htmlFor="desktop-servers">{t("desktop.servers")}</label>
                    <button type="button" onClick={addBuiltinServers}>{t("desktop.add_builtin_servers")}</button>
                  </div>
                  <textarea id="desktop-servers" rows={4} spellCheck={false} placeholder={"1.1.1.1\n8.8.8.8"} value={servers} onChange={event => setServers(event.target.value)} />
                </div>
              )}
              {source === "file" && (
                <div className="desktop-file">
                  {file && <span title={file}>{file}</span>}
                  <button type="button" onClick={() => useDialog("ChooseList", setFile)}>{t("desktop.choose_file")}</button>
                </div>
              )}
              <div className="desktop-field">
                <span>{t("desktop.domains")}</span>
                <div className="desktop-file">
                  <span title={useBuiltinDomains ? undefined : cfg.DomainsDataPath}>
                    {useBuiltinDomains ? t("desktop.builtin_domains") : cfg.DomainsDataPath}
                  </span>
                  <button type="button" onClick={() => useDialog("ChooseList", path => setOption("DomainsDataPath", path))}>
                    {t("desktop.choose_file")}
                  </button>
                </div>
                {!useBuiltinDomains && (
                  <button type="button" className="desktop-reset" onClick={() => setOption("DomainsDataPath", "@sampleDomains@")}>
                    {t("desktop.reset_domains")}
                  </button>
                )}
              </div>
              <div className="desktop-numbers">
                {["Duration", "Concurrency", "Workers"].map(key => (
                  <label className="desktop-field" key={key}>
                    <span>{t(`desktop.${key}`)}</span>
                    <input type="number" min={1} step={1} required value={cfg[key]}
                      onChange={event => setOption(key, event.target.value === "" ? "" : event.target.valueAsNumber)} />
                  </label>
                ))}
              </div>
              <div className="desktop-checks">
                {["PreferIPv4", "NoAAAARecord"].map(key => (
                  <label key={key}>
                    <input type="checkbox" checked={cfg[key]} onChange={event => setOption(key, event.target.checked)} />
                    {t(`desktop.${key}`)}
                  </label>
                ))}
              </div>
            </fieldset>
            <div className="desktop-run">
              <button type="submit" className="desktop-primary" disabled={busy}>{t("desktop.start")}</button>
              {running && <button type="button" disabled={progress?.status === "cancelling"}
                onClick={() => desktop("Cancel").catch(error => toast.error(showError(error)))}>{t("desktop.cancel")}</button>}
            </div>
          </form>
          <section className="desktop-progress" aria-label={t("desktop.progress")}>
            <header>
              <h1>{t("desktop.progress")}</h1>
              {(displayedProgress || starting || running) && (
                <span role="status">
                  {t(`desktop.status.${displayedProgress?.status ?? "running"}`)}
                  {items.length > 0 && <span className="desktop-count">{finished} / {items.length}</span>}
                </span>
              )}
            </header>
            {(items.length > 0 || starting || running) && (
              <div
                className="desktop-progress-bar"
                role="progressbar"
                aria-label={t("desktop.progress")}
                aria-valuemax={items.length || undefined}
                aria-valuenow={finished}
              >
                <div
                  className="desktop-progress-fill"
                  style={{ width: `${progressPercent}%` }}
                />
              </div>
            )}
            {displayedProgress?.error && <p role="alert" className="desktop-error">{displayedProgress.error}</p>}
            <div className="desktop-progress-list">
              <table>
                <thead>
                  <tr><th scope="col">{t("desktop.servers")}</th><th scope="col">{t("desktop.state")}</th></tr>
                </thead>
                <tbody>
                  {items.length ? items.map((entry, index) => (
                    <tr key={index}>
                      <td>{entry.server}</td>
                      <td>{t(`desktop.status.${entry.status}`)}</td>
                    </tr>
                  )) : !displayedProgress && <tr><td colSpan={2} className="desktop-empty">
                    {starting || running ? t("desktop.status.running") : t("desktop.empty")}
                  </td></tr>}
                </tbody>
              </table>
            </div>
          </section>
        </main>
      )}
    </div>
  );
}
