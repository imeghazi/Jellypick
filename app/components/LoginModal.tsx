"use client";
import React, { useState, FormEvent } from "react";
import { signIn } from "next-auth/react";
import { useRouter } from "next/navigation";
import { Modal } from "./ui/Modal";
import { Button } from "./ui/Button";
import { Input } from "./ui/Input";

export default function LoginModal({ onClose }: { onClose: () => void }) {
    const router = useRouter();
    const [username, setUsername] = useState("");
    const [password, setPassword] = useState("");
    const [error, setError] = useState("");
    const [loading, setLoading] = useState(false);

    const handleSubmit = async (e: FormEvent) => {
        e.preventDefault();
        setLoading(true);
        setError("");
        const result = await signIn("credentials", {
            username,
            password,
            redirect: false,
        });
        if (result?.error) {
            setError("Identifiants incorrects");
            setLoading(false);
        } else {
            router.push("/dashboard");
            router.refresh();
            onClose();
        }
    };

    return (
        <Modal isOpen={true} onClose={onClose} title="Connexion">
            {error && (
                <div className="password-req-box bg-red-50 text-red-500 border-red-200 mb-4">
                    {error}
                </div>
            )}
            <form onSubmit={handleSubmit} className="space-y-4">
                <Input
                    id="username"
                    label="Nom d'utilisateur"
                    value={username}
                    onChange={(e) => setUsername(e.target.value)}
                    required
                    autoFocus
                />
                <Input
                    id="password"
                    type="password"
                    label="Mot de passe"
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                    required
                />
                <Button
                    type="submit"
                    className="w-full mt-2"
                    isLoading={loading}
                >
                    Se connecter
                </Button>
            </form>
        </Modal>
    );
}
