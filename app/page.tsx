"use client";
import { useState, useEffect } from "react";
import { useSession } from "next-auth/react";
import { useRouter } from "next/navigation";
import LoginModal from "./components/LoginModal";
import { Button } from "./components/ui/Button";

export default function Home() {
    const { status } = useSession();
    const router = useRouter();
    const [showLogin, setShowLogin] = useState(false);

    useEffect(() => {
        if (status === "authenticated") router.push("/dashboard");
    }, [status, router]);

    if (status === "loading") return null;

    return (
        <div className="home-container">
            {/* Fond lumineux */}
            <div className="home-bg-glow" />

            <div className="home-content">
                <div className="flex flex-col items-center">
                    {/* LOGO AJOUTÉ ICI */}
                    <img 
                        src="/favicon.ico" 
                        alt="Logo Jellypick" 
                        className="w-64 h-64 mb-6 object-contain drop-shadow-2xl hover:scale-110 transition-transform duration-500" 
                    />

                    <h1 className="home-title">
                        <span className="gradient-text">Jellypick</span>
                    </h1>
                    
                    <p className="home-subtitle mt-8">
                        <i>Le film était presque parfait</i>
                    </p>
                </div>

                <div className="home-cta-container">
                    <Button
                        size="xl"
                        variant="primary"
                        onClick={() => setShowLogin(true)}
                        className="shadow-2xl px-12 py-6 text-lg"
                    >
                        Se connecter
                    </Button>
                </div>
            </div>

            {showLogin && <LoginModal onClose={() => setShowLogin(false)} />}
        </div>
    );
}