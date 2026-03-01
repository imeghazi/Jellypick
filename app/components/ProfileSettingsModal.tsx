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
    Trash2,
    Edit2,
    ChevronDown,
} from "lucide-react";
import { useNotification } from "./Notification";
import AddUserModal from "./AddUserModal";
import ConfirmationModal from "./ConfirmationModal";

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
                                className={`password-req-box ${isPasswordValid && doPasswordsMatch ? "password-req-valid" : "password-req-default"}`}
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

// --- SETTINGS (Thème) ---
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
                                className={`theme-card ${isActive ? "theme-card-active" : ""}`}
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
// --- ABOUT ---
const AboutContent = () => {
    return (
        <div className="settings-section-container">
            <div className="about-hero-card">
                <div className="about-bg-decoration"></div>
                <div className="about-hero-content">
                    <div className="flex justify-between items-start">
                        <div className="flex flex-col gap-1">
                            <div className="flex items-center gap-3 mb-2">
                                <img
                                    src="/favicon.ico"
                                    alt="Logo"
                                    className="w-8 h-8 object-contain"
                                />
                                <h4 className="about-title">Jellypick</h4>
                            </div>
                            <h5 className="about-subtitle italic">
                                Le film était presque parfait
                            </h5>
                        </div>
                        <span className="about-version-badge">
                            v{process.env.NEXT_PUBLIC_APP_VERSION}
                        </span>
                    </div>
                    <div className="pt-4">
                        <p className="settings-section-title !mb-2 !text-xs">
                            Stack Technique
                        </p>
                        <div className="about-stack-list">
                            <span className="about-stack-item">Next.js 16</span>
                            <span className="about-stack-item">Tailwind 4</span>
                            <span className="about-stack-item">Prisma 7</span>
                            <span className="about-stack-item">NextAuth 4</span>
                        </div>
                    </div>
                    <div className="about-footer">
                        <p className="about-footer-text">
                            Fait avec ❤️ (mais surtout des LLMs)
                        </p>
                        <p className="about-footer-text">
                            Développé par <strong>Imran M.</strong>, logo par{" "}
                            <strong>Camille G.</strong>
                        </p>
                    </div>
                </div>
            </div>
        </div>
    );
};

// --- SOUS-COMPOSANT : ÉDITEUR DE RÔLE ---
const RoleEditor = ({
    user,
    canEdit,
    onUpdate,
}: {
    user: any;
    canEdit: boolean;
    onUpdate: () => void;
}) => {
    const [isEditing, setIsEditing] = useState(false);
    const [loading, setLoading] = useState(false);
    const { showNotification } = useNotification();

    const currentRole = user.isAdmin
        ? "admin"
        : user.canCreateUsers
          ? "creator"
          : "user";

    const handleChange = async (newRole: string) => {
        setLoading(true);
        try {
            const res = await fetch("/api/admin/users/update-role", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ userId: user.id, role: newRole }),
            });
            if (res.ok) {
                showNotification("Rôle mis à jour", "success");
                onUpdate();
                setIsEditing(false);
            } else {
                const d = await res.json();
                showNotification(d.error || "Erreur", "error");
            }
        } catch (e) {
            showNotification("Erreur réseau", "error");
        } finally {
            setLoading(false);
        }
    };

    let badgeClass = "ui-badge-user";
    let label = "User";
    if (user.isAdmin) {
        badgeClass = "ui-badge-admin";
        label = "Admin";
    } else if (user.canCreateUsers) {
        badgeClass = "ui-badge-mod";
        label = "Modérateur";
    }

    return (
        <div className="w-[110px] h-[26px]">
            {isEditing ? (
                <div className="relative w-full h-full">
                    <select
                        className="appearance-none w-full h-full bg-white dark:bg-slate-800 border border-blue-300 dark:border-blue-700 text-slate-700 dark:text-slate-200 text-[10px] font-bold uppercase pl-2 pr-5 rounded-md outline-none focus:ring-2 focus:ring-blue-500 cursor-pointer shadow-sm"
                        value={currentRole}
                        onChange={(e) => handleChange(e.target.value)}
                        disabled={loading}
                        autoFocus
                        onBlur={() => setIsEditing(false)}
                    >
                        <option value="user">User</option>
                        <option value="creator">Modérateur</option>
                        <option value="admin">Admin</option>
                    </select>
                    <ChevronDown className="absolute right-1 top-1.5 w-3 h-3 text-slate-500 pointer-events-none" />
                    {loading && (
                        <div className="absolute inset-0 bg-white/50 flex items-center justify-center rounded-md">
                            <div className="w-3 h-3 border-2 border-blue-500 border-t-transparent rounded-full animate-spin"></div>
                        </div>
                    )}
                </div>
            ) : (
                <button
                    onClick={() => canEdit && setIsEditing(true)}
                    disabled={!canEdit}
                    className={`w-full h-full ${badgeClass} ui-badge ${canEdit ? "cursor-pointer hover:opacity-80 hover:shadow-sm transition-all group" : "cursor-default"}`}
                    title={canEdit ? "Cliquez pour modifier le rôle" : ""}
                >
                    <span className="flex-1 text-center">{label}</span>
                    {canEdit && (
                        <Edit2 className="w-3 h-3 ml-1 opacity-0 group-hover:opacity-50 transition-opacity absolute right-2" />
                    )}
                </button>
            )}
        </div>
    );
};

const UsersContent = () => {
    const { data: session } = useSession();
    // @ts-ignore
    const myId = session?.user?.id;
    // @ts-ignore
    const iAmAdmin = session?.user?.isAdmin === true;
    // @ts-ignore
    const iAmMod = session?.user?.canCreateUsers === true;

    const [users, setUsers] = useState<
        {
            id: string;
            username: string;
            name: string;
            isAdmin: boolean;
            canCreateUsers: boolean;
        }[]
    >([]);
    const [loading, setLoading] = useState(true);
    const [showAddUser, setShowAddUser] = useState(false);
    const [userToDelete, setUserToDelete] = useState<{
        id: string;
        username: string;
        name: string;
    } | null>(null);
    const { showNotification } = useNotification();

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

    const handleDelete = async () => {
        if (!userToDelete) return;
        try {
            const res = await fetch("/api/admin/users/delete", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ userId: userToDelete.id }),
            });
            if (res.ok) {
                const displayName = userToDelete.name || userToDelete.username;
                showNotification(
                    `Utilisateur ${displayName} supprimé`,
                    "success",
                );
                loadUsers();
            } else {
                const d = await res.json();
                showNotification(d.error || "Erreur suppression", "error");
            }
        } catch (e) {
            showNotification("Erreur réseau", "error");
        } finally {
            setUserToDelete(null);
        }
    };

    const canDelete = (targetUser: any) => {
        if (targetUser.id === myId) return false;
        if (iAmAdmin) return true;
        if (iAmMod) return !targetUser.isAdmin && !targetUser.canCreateUsers;
        return false;
    };

    const canEditRole = (targetUser: any) => {
        if (targetUser.id === myId) return false;
        return iAmAdmin;
    };

    return (
        <div className="flex flex-col min-h-0 h-full">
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

                                <th className="users-table-th text-center w-[150px]">
                                    Rôle
                                </th>
                                <th className="users-table-th w-10"></th>
                            </tr>
                        </thead>
                        <tbody className="divide-y divide-slate-100 dark:divide-slate-800">
                            {users.map((u) => (
                                <tr
                                    key={u.id}
                                    className="users-table-row group h-[60px]"
                                >
                                    <td className="users-table-td font-bold align-middle">
                                        {u.username}
                                    </td>

                                    <td className="users-table-td align-middle text-slate-500 dark:text-slate-400">
                                        {u.name || "-"}
                                    </td>

                                    <td className="users-table-td align-middle">
                                        <div className="flex justify-center w-full">
                                            <RoleEditor
                                                user={u}
                                                canEdit={canEditRole(u)}
                                                onUpdate={loadUsers}
                                            />
                                        </div>
                                    </td>

                                    <td className="users-table-td text-right p-2 align-middle">
                                        <div className="flex justify-end w-full">
                                            {canDelete(u) && (
                                                <button
                                                    onClick={() =>
                                                        setUserToDelete(u)
                                                    }
                                                    className="p-2 text-slate-400 hover:text-red-500 transition-colors rounded-lg hover:bg-red-50 dark:hover:bg-red-900/20"
                                                    title="Supprimer le compte"
                                                >
                                                    <Trash2 size={16} />
                                                </button>
                                            )}
                                        </div>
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
            {userToDelete && (
                <ConfirmationModal
                    isOpen={true}
                    title="Supprimer l'utilisateur"
                    message={`Êtes-vous sûr de vouloir supprimer "${userToDelete.name || userToDelete.username}" ?`}
                    confirmText="Supprimer"
                    variant="danger"
                    onConfirm={handleDelete}
                    onCancel={() => setUserToDelete(null)}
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
    // @ts-ignore
    const isMod = session?.user?.canCreateUsers === true;
    const hasUserAccess = isAdmin || isMod;
    const [activeTab, setActiveTab] = useState("profile");
    const adminEmail =
        process.env.NEXT_PUBLIC_ADMIN_EMAIL || "Pas d'email configuré";

    const tabs = [
        { id: "profile", label: "Mon Profil", icon: User },
        { id: "settings", label: "Préférences", icon: Settings },
        ...(hasUserAccess
            ? [{ id: "users", label: "Utilisateurs", icon: Shield }]
            : []),
        { id: "about", label: "À Propos", icon: Info },
    ];

    return (
        <Modal
            isOpen={true}
            onClose={onClose}
            title="Paramètres"
            maxWidth="max-w-5xl"
            showCloseButton={true}
        >
            <div className="settings-layout h-[75vh]">
                <div className="settings-sidebar">
                    {tabs.map((tab) => (
                        <button
                            key={tab.id}
                            onClick={() => setActiveTab(tab.id)}
                            className={`settings-nav-item ${activeTab === tab.id ? "settings-nav-item-active" : ""}`}
                        >
                            <tab.icon className="icon-md" /> {tab.label}
                        </button>
                    ))}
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
                    {activeTab === "users" && hasUserAccess && <UsersContent />}
                </div>
            </div>
        </Modal>
    );
}
