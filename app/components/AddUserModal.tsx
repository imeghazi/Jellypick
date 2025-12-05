"use client";
import React, { useState } from "react";
import { Modal } from "./ui/Modal";
import { Button } from "./ui/Button";
import { Input } from "./ui/Input";
import { useNotification } from "./Notification";

export default function AddUserModal({ onClose }: { onClose: () => void }) {
    const [username, setUsername] = useState("");
    const [name, setName] = useState("");
    const [generatedCreds, setGeneratedCreds] = useState<{
        username: string;
        password: string;
    } | null>(null);
    const [loading, setLoading] = useState(false);
    const { showNotification } = useNotification();

    const handleSubmit = async (e: React.FormEvent) => {
        e.preventDefault();
        setLoading(true);
        try {
            const res = await fetch("/api/admin/users/create", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ username, name }),
            });
            const data = await res.json();
            if (res.ok) {
                setGeneratedCreds(data);
                showNotification("Utilisateur créé avec succès !", "success");
            } else {
                showNotification(data.error || "Erreur", "error");
            }
        } catch (error) {
            showNotification("Erreur réseau", "error");
        } finally {
            setLoading(false);
        }
    };

    const copyToClipboard = (text: string) => {
        navigator.clipboard.writeText(text);
        showNotification("Copié !", "success");
    };

    return (
        <Modal isOpen={true} onClose={onClose} title="Ajouter un Utilisateur">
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
                                        copyToClipboard(generatedCreds.username)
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
                                        copyToClipboard(generatedCreds.password)
                                    }
                                >
                                    Copier
                                </Button>
                            </div>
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
    );
}
