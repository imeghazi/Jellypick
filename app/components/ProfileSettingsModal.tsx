"use client";
import React, { useState, useEffect } from "react";
import { useSession } from "next-auth/react";
import { Modal } from "./ui/Modal";
import { Button } from "./ui/Button";
import { Input } from "./ui/Input";
import { useTheme } from "../providers/ThemeProvider";
import {
    User,
    Settings,
    Info,
    Moon,
    Sun,
    Monitor,
    Shield,
    Lock,
    Plus,
    CheckCircle,
    AlertCircle,
} from "lucide-react";
import { useNotification } from "./Notification";
import AddUserModal from "./AddUserModal";

// --- PROFIL ---
const ProfileContent = ({ session, update, showNotification }: any) => {
    const [name, setName] = useState(session?.user?.name || "");
    const [password, setPassword] = useState("");
    const [confirmPassword, setConfirmPassword] = useState("");
    const [loading, setLoading] = useState(false);

    const passwordRegex = /^(?=.*[a-z])(?=.*[A-Z])(?=.*\d)(?=.*[\W_]).{12,}$/;
    const isPasswordValid = passwordRegex.test(password);
    const doPasswordsMatch = password === confirmPassword && password !== "";
    const isFormValid = !password || (isPasswordValid && doPasswordsMatch);

    const handleUpdate = async (e: React.FormEvent) => {
        e.preventDefault();
        if (password && !isFormValid) return;
        setLoading(true);
        try {
            await fetch("/api/profile/update", {
                method: "PUT",
                body: JSON.stringify({ name, password }),
            });
            await update({ name });
            showNotification("Profil mis à jour", "success");
            setPassword("");
            setConfirmPassword("");
        } catch (e) {
            showNotification("Erreur", "error");
        } finally {
            setLoading(false);
        }
    };

    return (
        <form onSubmit={handleUpdate} className="settings-section-container">
            <div className="settings-card">
                <h3 className="settings-section-title">
                    <User className="icon-md" /> Informations
                </h3>
                <Input
                    label="Nom affiché"
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                />
            </div>

            <div className="settings-card">
                <h3 className="settings-section-title">
                    <Lock className="icon-md" /> Sécurité
                </h3>
                <div className="space-y-4">
                    <Input
                        type="password"
                        label="Nouveau mot de passe"
                        value={password}
                        onChange={(e) => setPassword(e.target.value)}
                        placeholder="Laisser vide pour ne pas changer"
                    />
                    {password && (
                        <div className="space-y-4 pt-2 animate-fade-in">
                            <Input
                                type="password"
                                label="Confirmer le mot de passe"
                                value={confirmPassword}
                                onChange={(e) =>
                                    setConfirmPassword(e.target.value)
                                }
                            />
                            <div
                                className={`password-req-box ${
                                    isPasswordValid && doPasswordsMatch
                                        ? "password-req-valid"
                                        : "password-req-default"
                                }`}
                            >
                                <div className="mt-0.5">
                                    {isPasswordValid && doPasswordsMatch ? (
                                        <CheckCircle className="icon-sm" />
                                    ) : (
                                        <AlertCircle className="icon-sm" />
                                    )}
                                </div>
                                <div>
                                    <p className="font-bold mb-1">
                                        {isPasswordValid && doPasswordsMatch
                                            ? "Mot de passe valide"
                                            : "Critères requis :"}
                                    </p>
                                    <ul className="password-list">
                                        <li
                                            className={
                                                !isPasswordValid
                                                    ? "password-item-invalid"
                                                    : ""
                                            }
                                        >
                                            12 chars, Maj, Min, Chiffre, Symbole
                                        </li>
                                        <li
                                            className={
                                                !doPasswordsMatch
                                                    ? "password-item-invalid"
                                                    : ""
                                            }
                                        >
                                            Correspondance
                                        </li>
                                    </ul>
                                </div>
                            </div>
                        </div>
                    )}
                </div>
            </div>

            <div className="pt-2">
                <Button
                    type="submit"
                    isLoading={loading}
                    disabled={password !== "" && !isFormValid}
                    fullWidth
                    size="lg"
                >
                    Enregistrer les modifications
                </Button>
            </div>
        </form>
    );
};

// --- PREFERENCES ---
const SettingsContent = () => {
    const { theme, setTheme } = useTheme();
    const themes = [
        { id: "light", label: "Clair", icon: Sun },
        { id: "dark", label: "Sombre", icon: Moon },
        { id: "system", label: "Système", icon: Monitor },
    ];

    return (
        <div className="settings-section-container">
            <div className="settings-card">
                <h3 className="settings-section-title">Apparence</h3>
                <div className="settings-theme-grid">
                    {themes.map((t) => {
                        const Icon = t.icon;
                        const isActive = theme === t.id;
                        return (
                            <button
                                key={t.id}
                                onClick={() => setTheme(t.id as any)}
                                className={`theme-card ${
                                    isActive ? "theme-card-active" : ""
                                }`}
                            >
                                <div className="theme-card-icon">
                                    <Icon className="icon-lg" />
                                </div>
                                <span className="theme-card-label">
                                    {t.label}
                                </span>
                            </button>
                        );
                    })}
                </div>
            </div>
        </div>
    );
};

// --- A PROPOS ---
const AboutContent = () => {
    return (
        <div className="settings-section-container">
            <div className="about-hero-card">
                <div className="about-bg-decoration"></div>
                <div className="about-hero-content">
                    <div className="flex justify-between items-start">
                        <div className="flex flex-col gap-1">
                            {/* LOGO AJOUTÉ ICI */}
                            <div className="flex items-center gap-3 mb-2">
                                <img src="/favicon.ico" alt="Logo" className="w-8 h-8 object-contain" />
                                <h4 className="about-title">Jellypick</h4>
                            </div>
                            <h5 className="about-subtitle italic">Le film était presque parfait</h5>
                        </div>
                        <span className="about-version-badge">
                            0.1.0 (Beta)
                        </span>
                    </div>

                    <div className="pt-4">
                        <p className="settings-section-title !mb-2 !text-xs">
                            Stack Technique
                        </p>
                        <div className="about-stack-list">
                            <span className="about-stack-item">Next.js 16</span>
                            <span className="about-stack-item">Tailwind v4</span>
                            <span className="about-stack-item">Prisma 7</span>
                            <span className="about-stack-item">NextAuth v4</span>
                        </div>
                    </div>

                    <div className="about-footer">
                        <p className="about-footer-text">
                            Fait avec ❤️ (mais surtout des LLMs)
                        </p>
                        <p className="about-footer-text">
                            Développé par <strong>Imran M.</strong>
                        </p>
                    </div>
                </div>
            </div>
        </div>
    );
};

// --- USERS ---
const UsersContent = () => {
    const [users, setUsers] = useState<
        { id: string; username: string; name: string; isAdmin: boolean }[]
    >([]);
    const [loading, setLoading] = useState(true);
    const [showAddUser, setShowAddUser] = useState(false);

    const loadUsers = () => {
        setLoading(true);
        fetch("/api/users")
            .then((res) => res.json())
            .then((data) => setUsers(data))
            .finally(() => setLoading(false));
    };

    useEffect(() => {
        loadUsers();
    }, []);

    return (
        <div className="h-full flex flex-col">
            <div className="users-header">
                <h3 className="settings-section-title mb-0">
                    Gestion Utilisateurs ({users.length})
                </h3>
                <Button
                    size="sm"
                    icon={<Plus className="icon-sm" />}
                    onClick={() => setShowAddUser(true)}
                >
                    Ajouter
                </Button>
            </div>
            {loading ? (
                <div className="users-loading">Chargement...</div>
            ) : (
                <div className="users-table-container">
                    <table className="users-table">
                        <thead className="users-table-head">
                            <tr>
                                <th className="users-table-th">Pseudo</th>
                                <th className="users-table-th">Nom</th>
                                <th className="users-table-th text-right">
                                    Rôle
                                </th>
                            </tr>
                        </thead>
                        <tbody className="divide-y divide-slate-100 dark:divide-slate-800">
                            {users.map((u) => (
                                <tr key={u.id} className="users-table-row">
                                    <td className="users-table-td font-bold">
                                        {u.username}
                                    </td>
                                    <td className="users-table-td">
                                        {u.name || "-"}
                                    </td>
                                    <td className="users-table-td text-right">
                                        {u.isAdmin ? (
                                            <span className="ui-badge ui-badge-admin">
                                                Admin
                                            </span>
                                        ) : (
                                            <span className="ui-badge ui-badge-user">
                                                User
                                            </span>
                                        )}
                                    </td>
                                </tr>
                            ))}
                        </tbody>
                    </table>
                </div>
            )}
            {showAddUser && (
                <AddUserModal
                    onClose={() => {
                        setShowAddUser(false);
                        loadUsers();
                    }}
                />
            )}
        </div>
    );
};

// --- MAIN ---
interface ProfileSettingsModalProps {
    onClose: () => void;
}

export default function ProfileSettingsModal({
    onClose,
}: ProfileSettingsModalProps) {
    const { data: session, update } = useSession();
    const { showNotification } = useNotification();

    // @ts-ignore
    const isAdmin = session?.user?.isAdmin === true;
    const [activeTab, setActiveTab] = useState("profile");

    // Récupération email admin
    const adminEmail =
        process.env.NEXT_PUBLIC_ADMIN_EMAIL || "Pas d'email configuré";

    const tabs = [
        { id: "profile", label: "Mon Profil", icon: User },
        { id: "settings", label: "Préférences", icon: Settings },
        // ORDRE MODIFIÉ : Users avant About
        ...(isAdmin
            ? [{ id: "users", label: "Utilisateurs", icon: Shield }]
            : []),
        { id: "about", label: "À Propos", icon: Info },
    ];

    return (
        <Modal
            isOpen={true}
            onClose={onClose}
            title="Paramètres"
            maxWidth="max-w-4xl"
            showCloseButton={true}
        >
            <div className="settings-layout">
                <div className="settings-sidebar">
                    {tabs.map((tab) => {
                        const Icon = tab.icon;
                        return (
                            <button
                                key={tab.id}
                                onClick={() => setActiveTab(tab.id)}
                                className={`settings-nav-item ${
                                    activeTab === tab.id
                                        ? "settings-nav-item-active"
                                        : ""
                                }`}
                            >
                                <Icon className="icon-md" />
                                {tab.label}
                            </button>
                        );
                    })}
                    <div className="mt-auto pt-4 md:block hidden">
                        <div className="settings-help-card">
                            <Info className="icon-lg text-primary mx-auto mb-2 opacity-80" />
                            <p className="settings-help-text">
                                Besoin d'aide ?
                            </p>
                            <a
                                href={`mailto:${adminEmail}`}
                                className="settings-help-link"
                            >
                                {adminEmail}
                            </a>
                        </div>
                    </div>
                </div>
                <div className="settings-content-area">
                    {activeTab === "profile" && (
                        <ProfileContent
                            session={session}
                            update={update}
                            showNotification={showNotification}
                        />
                    )}
                    {activeTab === "settings" && <SettingsContent />}
                    {activeTab === "about" && <AboutContent />}
                    {activeTab === "users" && isAdmin && <UsersContent />}
                </div>
            </div>
        </Modal>
    );
}
