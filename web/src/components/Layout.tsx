import { useState } from "react";
import { Link, NavLink, Outlet } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { api } from "../api/client";
import { useAuth } from "../auth/AuthContext";
import { roleLabel } from "../lib/format";
import Icon, { type IconName } from "./Icon";
import PasswordDialog from "./PasswordDialog";
import type { Role } from "../api/types";

export interface NavItem { to: string; label: string; icon: IconName; min: Role; end?: boolean }

export const NAV_GROUPS: { title: string; items: NavItem[] }[] = [
  { title: "Vigilancia", items: [
    { to: "/", label: "Resumen", icon: "grid", min: "readonly", end: true },
    { to: "/alertas", label: "Alertas", icon: "bell", min: "readonly" },
    { to: "/actividad", label: "Actividad", icon: "act", min: "readonly" },
  ] },
  { title: "Parque", items: [
    { to: "/inventario", label: "Inventario", icon: "pc", min: "readonly" },
    { to: "/usuarios", label: "Usuarios", icon: "users", min: "readonly" },
    { to: "/licencias", label: "Licencias", icon: "key", min: "readonly" },
    { to: "/actas", label: "Doc. Entrega", icon: "file", min: "readonly" },
  ] },
  { title: "Control", items: [
    { to: "/grupos", label: "Grupos", icon: "layers", min: "readonly" },
    { to: "/politicas", label: "Políticas", icon: "shield", min: "readonly" },
    { to: "/software", label: "Software", icon: "box", min: "readonly" },
    { to: "/despliegues", label: "Despliegues", icon: "send", min: "readonly" },
    { to: "/parches", label: "Parches", icon: "wrench", min: "readonly" },
    { to: "/scripts", label: "Scripts", icon: "term", min: "readonly" },
    { to: "/automatizaciones", label: "Automatizaciones", icon: "zap", min: "readonly" },
    { to: "/informes", label: "Informes", icon: "chart", min: "readonly" },
  ] },
  { title: "Administración", items: [
    { to: "/inscripcion", label: "Inscripción", icon: "qr", min: "operator" },
    { to: "/administradores", label: "Administradores", icon: "adm", min: "admin" },
    { to: "/auditoria", label: "Auditoría", icon: "clip", min: "admin" },
    { to: "/integraciones/avisos", label: "Avisos", icon: "mega", min: "admin" },
    { to: "/integraciones/android", label: "Android", icon: "and", min: "admin" },
    { to: "/ajustes", label: "Ajustes", icon: "set", min: "admin" },
  ] },
];

/** Alertas sin resolver, para el contador del menú. */
function useOpenAlerts(enabled: boolean): number {
  const q = useQuery({ queryKey: ["alert-counts"], queryFn: () => api<Record<string, number>>("GET", "/alerts/counts"), enabled, refetchInterval: 60_000 });
  return Object.values(q.data ?? {}).reduce((a, b) => a + b, 0);
}

export default function Layout() {
  const { me, can, logout } = useAuth();
  const openAlerts = useOpenAlerts(!!me);
  const [changing, setChanging] = useState(false);
  const [notice, setNotice] = useState("");
  return (
    <div className="shell">
      <aside className="sidebar">
        <div className="brand">
          <span className="brand-mark" aria-hidden="true"><Icon name="layers" size={16} /></span>
          <span className="brand-name">MDM</span>
        </div>
        <nav aria-label="Principal">
          {NAV_GROUPS.map((g) => {
            const items = g.items.filter((l) => can(l.min));
            if (items.length === 0) return null;
            return (
              <div className="nav-group" key={g.title}>
                <h2 className="nav-group-title">{g.title}</h2>
                <ul>
                  {items.map((l) => (
                    <li key={l.to}>
                      <NavLink to={l.to} end={l.end}>
                        <Icon name={l.icon} />
                        <span>{l.label}</span>
                        {l.to === "/alertas" && openAlerts > 0 && <> <span className="nav-badge">{openAlerts}</span><span className="visually-hidden"> sin resolver</span></>}
                      </NavLink>
                    </li>
                  ))}
                </ul>
              </div>
            );
          })}
        </nav>
        {me && (
          <div className="whoami">
            <span className="whoami-email">{me.email}</span>
            <span className="whoami-role">{roleLabel(me.role)}</span>
            <button className="btn btn-quiet" onClick={() => setChanging(true)}>Cambiar mi contraseña</button>
            <button className="btn btn-quiet" onClick={() => void logout()}>Cerrar sesión</button>
          </div>
        )}
      </aside>
      <div className="main-col">
      <div className="topbar">
        <Link className="searchbar" to="/inventario"><Icon name="search" size={16} /><span>Buscar equipo, persona o nº de serie</span></Link>
      </div>
      <main className="content" id="contenido">
        {notice && (
          <p className="form-ok" role="status">
            {notice} <button className="btn btn-quiet btn-small" onClick={() => setNotice("")}>Cerrar</button>
          </p>
        )}
        <Outlet />
      </main>
      </div>
      {changing && (
        <PasswordDialog onDone={(msg) => { setChanging(false); setNotice(msg); }} onCancel={() => setChanging(false)} />
      )}
    </div>
  );
}
