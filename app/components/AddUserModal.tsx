"use client";
import React, { useState } from "react";
import { Modal } from "./ui/Modal";
import { Button } from "./ui/Button";
import { Input } from "./ui/Input";
// Assurez-vous d'importer le composant Notification en plus du hook
import { useNotification, Notification } from "./Notification";
import { useSession } from "next-auth/react";

export default function AddUserModal({ onClose }: { onClose: () => void }) {
    const { data: session } = useSession();
    // @ts-ignore
    const isAdmin = session?.user?.isAdmin === true;

    const [username, setUsername] = useState("");
    const [name, setName] = useState("");
    const [password, setPassword] = useState("");
    const [role, setRole] = useState("user");

    const [generatedCreds, setGeneratedCreds] = useState<{
        username: string;
        password: string;
    } | null>(null);
    const [loading, setLoading] = useState(false);

    // --- CORRECTION 1 : On récupère aussi la liste 'notifications' et la fonction 'close' ---
    const { showNotification, notifications, closeNotification } =
        useNotification();

    const handleSubmit = async (e: React.FormEvent) => {
        e.preventDefault();
        setLoading(true);

        try {
            const res = await fetch("/api/admin/users/create", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({
                    username: username.trim(),
                    name: name.trim(),
                    role,
                    password: password.trim(),
                }),
            });

            let data;
            try {
                data = await res.json();
            } catch (err) {
                throw new Error("Erreur serveur inattendue");
            }

            if (res.ok) {
                setGeneratedCreds(data);
                showNotification("Utilisateur créé avec succès !", "success");
            } else {
                const errorMessage = data.error || "Une erreur est survenue";

                showNotification(errorMessage, "error");
            }
        } catch (error: any) {
            showNotification(
                error.message || "Erreur de connexion au serveur",
                "error",
            );
        } finally {
            setLoading(false);
        }
    };

    const copyToClipboard = (text: string) => {
        navigator.clipboard.writeText(text);
        showNotification("Copié !", "success");
    };

    return (
        <>
            <div className="notification-toast-container">
                {notifications.map((n) => (
                    <Notification
                        key={n.id}
                        {...n}
                        onClose={closeNotification}
                    />
                ))}
            </div>

            <Modal
                isOpen={true}
                onClose={onClose}
                title="Ajouter un Utilisateur"
            >
                {generatedCreds ? (
                    <div className="add-user-success-box">
                        <div className="add-user-success-header">
                            ✅ Utilisateur créé !
                        </div>
                        <div className="space-y-3">
                            <div className="add-user-cred-box">
                                <div className="flex items-center justify-between">
                                    <code className="add-user-code">
                                        {generatedCreds.username}
                                    </code>
                                    <Button
                                        variant="ghost"
                                        size="sm"
                                        onClick={() =>
                                            copyToClipboard(
                                                generatedCreds.username,
                                            )
                                        }
                                    >
                                        Copier
                                    </Button>
                                </div>
                            </div>
                            <div className="add-user-cred-box">
                                <div className="flex items-center justify-between">
                                    <code className="add-user-code select-all">
                                        {generatedCreds.password}
                                    </code>
                                    <Button
                                        variant="ghost"
                                        size="sm"
                                        onClick={() =>
                                            copyToClipboard(
                                                generatedCreds.password,
                                            )
                                        }
                                    >
                                        Copier
                                    </Button>
                                </div>
                                <p className="text-[10px] text-emerald-600 mt-1 text-center">
                                    {password.trim()
                                        ? "(Mot de passe manuel)"
                                        : "(Mot de passe généré)"}
                                </p>
                            </div>
                        </div>
                        <Button
                            onClick={onClose}
                            className="w-full"
                            variant="outline"
                        >
                            Fermer
                        </Button>
                    </div>
                ) : (
                    <form onSubmit={handleSubmit} className="space-y-5">
                        <Input
                            id="new-username"
                            label="Pseudo"
                            value={username}
                            onChange={(e) => setUsername(e.target.value)}
                            required
                            autoFocus
                        />
                        <Input
                            id="new-name"
                            label="Nom (Optionnel)"
                            value={name}
                            onChange={(e) => setName(e.target.value)}
                        />

                        <Input
                            id="new-password"
                            label="Mot de passe (Optionnel)"
                            type="text"
                            value={password}
                            onChange={(e) => setPassword(e.target.value)}
                            placeholder="Laisser vide pour générer aléatoirement"
                        />

                        {isAdmin && (
                            <div className="ui-input-wrapper">
                                <label className="ui-input-label">
                                    Rôle & Permissions
                                </label>
                                <div className="grid grid-cols-1 sm:grid-cols-3 gap-2">
                                    <button
                                        type="button"
                                        onClick={() => setRole("user")}
                                        className={`px-3 py-2 rounded-lg text-xs font-bold border transition-all ${role === "user" ? "bg-blue-50 border-blue-500 text-blue-700" : "border-slate-200 text-slate-500 hover:bg-slate-50"}`}
                                    >
                                        Utilisateur
                                    </button>
                                    <button
                                        type="button"
                                        onClick={() => setRole("creator")}
                                        className={`px-3 py-2 rounded-lg text-xs font-bold border transition-all ${role === "creator" ? "bg-purple-50 border-purple-500 text-purple-700" : "border-slate-200 text-slate-500 hover:bg-slate-50"}`}
                                    >
                                        Modérateur
                                    </button>
                                    <button
                                        type="button"
                                        onClick={() => setRole("admin")}
                                        className={`px-3 py-2 rounded-lg text-xs font-bold border transition-all ${role === "admin" ? "bg-red-50 border-red-500 text-red-700" : "border-slate-200 text-slate-500 hover:bg-slate-50"}`}
                                    >
                                        Admin
                                    </button>
                                </div>
                                <p className="text-[10px] text-slate-400 mt-1">
                                    {role === "user" &&
                                        "Accès standard aux soirées."}
                                    {role === "creator" &&
                                        "Peut gérer les utilisateurs."}
                                    {role === "admin" &&
                                        "Accès total au système."}
                                </p>
                            </div>
                        )}

                        <div className="flex gap-3 pt-3">
                            <Button
                                type="button"
                                variant="outline"
                                className="flex-1"
                                onClick={onClose}
                            >
                                Annuler
                            </Button>
                            <Button
                                type="submit"
                                className="flex-1"
                                isLoading={loading}
                            >
                                Créer
                            </Button>
                        </div>
                    </form>
                )}
            </Modal>
        </>
    );
}
