"use client";
import React, { useEffect, useState } from "react";
import { useSession } from "next-auth/react";
import { useRouter } from "next/navigation";
import Link from "next/link";

// Composants
import Navbar from "../components/Navbar";
import MovieCard from "../components/MovieCard";
import VotingInterface from "../components/VotingInterface";
import PartyDetailsModal from "../components/PartyDetailsModal";
import MovieDetailsModal from "../components/MovieDetailsModal";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Modal";
import { Input } from "../components/ui/Input";
import { Notification, useNotification } from "../components/Notification";
import ConfirmationModal from "../components/ConfirmationModal";
// AJOUT : Import de Trash2 pour le bouton supprimer
import { Calendar, User, Users, CheckCircle2, Trash2 } from "lucide-react";
import { formatDate } from "../utils/format";

// --- TYPES ---
interface Movie {
    id: string;
    tmdbId: number;
    title: string;
    posterPath: string | null;
    submittedBy: {
        username: string;
        name: string | null;
    };
    submittedById?: string;
    isVetoed: boolean;
}

interface Winner {
    title: string;
    posterPath: string | null;
    score: number;
}

interface PartyStats {
    totalParticipants: number;
    finishedProposing: number;
    finishedVetoing: number;
    finishedVoting: number;
}

interface PartyData {
    id: string;
    name: string;
    status: "OPEN" | "VETOING" | "VOTING" | "CLOSED";
    date: string;
    creator: {
        username: string;
        name: string | null;
    };
    creatorId: string;
    participants: string[];
    movies: Movie[];
    maxProposals: number;
    maxVetos: number;
    userProposalCount: number;
    userVetoCount: number;
    hasUserVetoed: boolean;
    winners?: Winner[];
    stats: PartyStats;
}

interface UserSelect {
    id: string;
    username: string;
}

interface CustomUser {
    id: string;
    username: string;
    name?: string | null;
    image?: string | null;
    isAdmin?: boolean;
}

export default function Dashboard() {
    const { data: session, status } = useSession();
    const user = session?.user as CustomUser | undefined;
    const router = useRouter();

    const [parties, setParties] = useState<PartyData[]>([]);
    const [loading, setLoading] = useState(true);

    // Modales
    const [showCreateModal, setShowCreateModal] = useState(false);
    const [detailsParty, setDetailsParty] = useState<{
        id: string;
        name: string;
    } | null>(null);
    const [selectedMovie, setSelectedMovie] = useState<{
        movie: any;
        partyId: string;
    } | null>(null);
    const [confirmationModal, setConfirmationModal] = useState<any>(null);

    // Formulaire Création
    const [newPartyName, setNewPartyName] = useState("");
    const [maxProposals, setMaxProposals] = useState(3);
    const [maxVetos, setMaxVetos] = useState(1);
    const [availableUsers, setAvailableUsers] = useState<UserSelect[]>([]);
    const [selectedUsers, setSelectedUsers] = useState<string[]>([]);

    const { notifications, showNotification, closeNotification } =
        useNotification();

    // --- AUTO RELOAD & AUTH ---
    useEffect(() => {
        if (status === "unauthenticated") router.push("/");
        if (status === "authenticated") {
            fetchParties();
            const interval = setInterval(() => {
                fetchParties(true);
            }, 5000);
            return () => clearInterval(interval);
        }
    }, [status, router]);

    // --- LOGIQUE METIER ---

    const fetchParties = async (silent = false) => {
        if (!silent) setLoading(true);
        try {
            const res = await fetch("/api/dashboard");
            if (res.ok) {
                const data = await res.json();
                setParties(data.parties);
            }
        } catch (err) {
            console.error(err);
        } finally {
            if (!silent) setLoading(false);
        }
    };

    const openCreateModal = async () => {
        setShowCreateModal(true);
        try {
            const res = await fetch("/api/users");
            if (res.ok) setAvailableUsers(await res.json());
        } catch (e) {
            showNotification("Erreur users", "error");
        }
    };

    const handleCreateParty = async () => {
        if (!newPartyName.trim())
            return showNotification("Nom requis", "warning");
        try {
            const res = await fetch("/api/party/create", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({
                    name: newPartyName,
                    participantIds: selectedUsers,
                    maxProposals: Number(maxProposals),
                    maxVetos: Number(maxVetos),
                }),
            });
            if (res.ok) {
                setShowCreateModal(false);
                setNewPartyName("");
                setMaxProposals(3);
                setMaxVetos(1);
                setSelectedUsers([]);
                showNotification("Soirée créée !", "success");
                fetchParties();
            }
        } catch (e) {
            showNotification("Erreur réseau", "error");
        }
    };

    // AJOUT : Fonction de suppression de soirée
    const handleDeleteParty = (partyId: string, partyName: string) => {
        setConfirmationModal({
            isOpen: true,
            title: "Supprimer la soirée",
            message: `Êtes-vous sûr de vouloir supprimer définitivement "${partyName}" ? Cette action est irréversible.`,
            variant: "danger",
            confirmText: "Supprimer",
            onConfirm: async () => {
                try {
                    const res = await fetch("/api/party/delete", {
                        method: "POST",
                        headers: { "Content-Type": "application/json" },
                        body: JSON.stringify({ partyId }),
                    });

                    if (res.ok) {
                        showNotification(
                            "Soirée supprimée avec succès",
                            "success",
                        );
                        // Mise à jour optimiste de l'UI
                        setParties(parties.filter((p) => p.id !== partyId));
                    } else {
                        const d = await res.json();
                        showNotification(
                            d.error || "Erreur lors de la suppression",
                            "error",
                        );
                    }
                } catch (e) {
                    showNotification("Erreur réseau", "error");
                } finally {
                    setConfirmationModal(null);
                }
            },
            onCancel: () => setConfirmationModal(null),
        });
    };

    const handleRemoveMovie = (movieId: string, movieTitle: string) => {
        setConfirmationModal({
            isOpen: true,
            title: "Supprimer",
            message: `Retirer "${movieTitle}" ?`,
            variant: "danger",
            confirmText: "Supprimer",
            onConfirm: async () => {
                try {
                    const res = await fetch("/api/proposals/delete", {
                        method: "POST",
                        headers: { "Content-Type": "application/json" },
                        body: JSON.stringify({ movieId }),
                    });
                    if (res.ok) {
                        showNotification("Film retiré", "success");
                        fetchParties();
                    } else {
                        const d = await res.json();
                        showNotification(d.error || "Erreur", "error");
                    }
                } catch (e) {
                    showNotification("Erreur réseau", "error");
                } finally {
                    setConfirmationModal(null);
                }
            },
            onCancel: () => setConfirmationModal(null),
        });
    };

    const changeStatus = async (partyId: string, newStatus: string) => {
        const action =
            newStatus === "VETOING"
                ? "Ouvrir les Vétos"
                : newStatus === "VOTING"
                  ? "Lancer les votes"
                  : "Clôturer";

        setConfirmationModal({
            isOpen: true,
            title: action,
            message: `Confirmer : ${action} ?`,
            onConfirm: async () => {
                await fetch("/api/party/status", {
                    method: "POST",
                    body: JSON.stringify({ partyId, status: newStatus }),
                });
                fetchParties();
                setConfirmationModal(null);
            },
            onCancel: () => setConfirmationModal(null),
            variant: "warning",
        });
    };

    const handleVeto = async (movie: Movie, partyId: string) => {
        const party = parties.find((p) => p.id === partyId);
        if (!party) return;

        const isFull = party.userVetoCount >= party.maxVetos;
        const isSwitchMode = party.maxVetos === 1 && isFull;

        if (isFull && !isSwitchMode && !movie.isVetoed) {
            return showNotification(
                `Limite atteinte. Retire un véto d'abord.`,
                "error",
            );
        }

        let message = `Mettre un véto sur "${movie.title}" ?`;
        let variant: "danger" | "warning" | "info" = "danger";
        let confirmText = "Confirmer";

        if (movie.isVetoed) {
            message = `Retirer ton véto sur "${movie.title}" ?`;
            variant = "info";
            confirmText = "Retirer";
        } else if (isSwitchMode) {
            message = `⚠️ Remplacer ton ancien véto par celui-ci ?`;
            variant = "warning";
            confirmText = "Remplacer";
        }

        setConfirmationModal({
            isOpen: true,
            title: "Gestion Veto",
            message: message,
            variant: variant as any,
            confirmText: confirmText,
            onConfirm: async () => {
                try {
                    const res = await fetch("/api/veto", {
                        method: "POST",
                        body: JSON.stringify({ movieId: movie.id }),
                    });
                    if (res.ok) {
                        showNotification("Mis à jour !", "success");
                        fetchParties();
                        setSelectedMovie(null);
                    } else {
                        const d = await res.json();
                        showNotification(d.error || "Erreur", "error");
                    }
                } catch (e) {
                    showNotification("Erreur réseau", "error");
                } finally {
                    setConfirmationModal(null);
                }
            },
            onCancel: () => setConfirmationModal(null),
        });
    };

    const openDetails = (movie: Movie, partyId: string) => {
        const mappedMovie = {
            id: movie.tmdbId,
            title: movie.title,
            poster_path: movie.posterPath,
            overview: "",
            release_date: "",
        };
        setSelectedMovie({ movie: mappedMovie as any, partyId });
    };

    const getStatusClass = (status: string) => {
        switch (status) {
            case "OPEN":
                return "badge-status-open";
            case "VETOING":
                return "badge-status-vetoing";
            case "VOTING":
                return "badge-status-voting";
            case "CLOSED":
                return "badge-status-closed";
            default:
                return "badge-status-base";
        }
    };

    const getStatusLabel = (status: string) => {
        switch (status) {
            case "OPEN":
                return "OUVERT (Ajout)";
            case "VETOING":
                return "PHASE VÉTO";
            case "VOTING":
                return "VOTES EN COURS";
            case "CLOSED":
                return "TERMINÉ";
            default:
                return status;
        }
    };

    const renderGroupProgress = (party: PartyData) => {
        if (party.status === "CLOSED") return null;
        let current = 0;
        let total = party.stats.totalParticipants;
        let icon = "👥";
        let label = "Groupe";

        if (party.status === "OPEN") {
            current = party.stats.finishedProposing;
            icon = "🎬";
        } else if (party.status === "VETOING") {
            current = party.stats.finishedVetoing;
            icon = "🚫";
        } else if (party.status === "VOTING") {
            current = party.stats.finishedVoting;
            icon = "🗳️";
        }

        const isComplete = current === total && total > 0;

        return (
            <div
                className={`limit-badge flex items-center gap-1.5 ${isComplete ? "bg-emerald-100 text-emerald-800 border-emerald-200" : "bg-slate-100 text-slate-600 border-slate-200 dark:bg-slate-800 dark:text-slate-300 dark:border-slate-700"}`}
            >
                <span className="text-[10px] uppercase font-bold opacity-70 mr-1">
                    {label}
                </span>
                <span>
                    {icon} {current}/{total}
                </span>
                {isComplete && (
                    <CheckCircle2 size={12} className="text-emerald-600" />
                )}
            </div>
        );
    };

    if (status === "loading" || loading)
        return (
            <div className="users-loading">
                <div className="animate-spin h-8 w-8 border-4 border-blue-500 border-t-transparent rounded-full" />
            </div>
        );

    const isAdmin = user?.isAdmin === true;
    const currentUserId = user?.id;

    return (
        <div className="dashboard-wrapper">
            <Navbar />
            <div className="notification-toast-container">
                {notifications.map((n) => (
                    <Notification
                        key={n.id}
                        {...n}
                        onClose={closeNotification}
                    />
                ))}
            </div>

            <div className="dashboard-container">
                <div className="dashboard-header-row">
                    <div>
                        <h1 className="dashboard-title">📅 Mes Soirées</h1>
                    </div>
                    <Button
                        onClick={openCreateModal}
                        className="shadow-lg shadow-primary/20"
                    >
                        Nouvelle Soirée
                    </Button>
                </div>

                {parties.length === 0 ? (
                    <div className="dashboard-empty-state">
                        <h3 className="text-xl font-medium text-slate-700 dark:text-slate-300 mb-2">
                            Aucune soirée active
                        </h3>
                        <p className="text-slate-500">
                            {isAdmin
                                ? "Lancez une session !"
                                : "Attendez une invitation."}
                        </p>
                    </div>
                ) : (
                    <div className="dashboard-grid">
                        {parties.map((party) => {
                            const isCreator =
                                party.creatorId === currentUserId || isAdmin;
                            return (
                                <div key={party.id} className="party-card">
                                    <div className="party-header">
                                        <div>
                                            <div className="party-title-group">
                                                <h2 className="party-name">
                                                    {party.name}
                                                </h2>
                                                <span
                                                    className={`badge-status-base ${getStatusClass(party.status)}`}
                                                >
                                                    {getStatusLabel(
                                                        party.status,
                                                    )}
                                                </span>
                                            </div>
                                            <div className="party-meta-row">
                                                <div className="party-meta-item">
                                                    <Calendar className="party-meta-icon" />
                                                    <span>
                                                        {formatDate(
                                                            new Date(
                                                                party.date,
                                                            ),
                                                        )}
                                                    </span>
                                                </div>
                                                <div className="party-meta-item">
                                                    <User className="party-meta-icon" />
                                                    <span>
                                                        {party.creator.name ||
                                                            party.creator
                                                                .username}
                                                    </span>
                                                </div>
                                                <div className="party-meta-item">
                                                    <Users className="party-meta-icon" />
                                                    <span>
                                                        {
                                                            party.stats
                                                                .totalParticipants
                                                        }
                                                    </span>
                                                </div>
                                            </div>
                                            <div className="flex flex-wrap items-center gap-3 mt-3">
                                                <div className="flex gap-2">
                                                    <span
                                                        className={`limit-badge ${party.userProposalCount < party.maxProposals ? "limit-badge-success" : "limit-badge-error"}`}
                                                        title="Mes films"
                                                    >
                                                        🎬{" "}
                                                        {
                                                            party.userProposalCount
                                                        }
                                                        /{party.maxProposals}
                                                    </span>
                                                    <span
                                                        className={`limit-badge ${party.userVetoCount < party.maxVetos ? "limit-badge-success" : "limit-badge-error"}`}
                                                        title="Mes vétos"
                                                    >
                                                        🚫 {party.userVetoCount}
                                                        /{party.maxVetos}
                                                    </span>
                                                </div>
                                                {party.status !== "CLOSED" && (
                                                    <div className="w-px h-6 bg-slate-200 dark:bg-slate-700 mx-1"></div>
                                                )}
                                                {renderGroupProgress(party)}
                                            </div>
                                        </div>

                                        <div className="party-actions flex flex-col items-end gap-2">
                                            <div className="flex gap-2">
                                                {party.status === "CLOSED" && (
                                                    <Button
                                                        variant="secondary"
                                                        onClick={() =>
                                                            setDetailsParty({
                                                                id: party.id,
                                                                name: party.name,
                                                            })
                                                        }
                                                    >
                                                        Détails
                                                    </Button>
                                                )}
                                                {isCreator && (
                                                    <>
                                                        {party.status ===
                                                            "OPEN" && (
                                                            <Button
                                                                variant="primary"
                                                                size="sm"
                                                                onClick={() =>
                                                                    changeStatus(
                                                                        party.id,
                                                                        "VETOING",
                                                                    )
                                                                }
                                                                icon="🚫"
                                                            >
                                                                Phase de Veto
                                                            </Button>
                                                        )}
                                                        {party.status ===
                                                            "VETOING" && (
                                                            <Button
                                                                variant="primary"
                                                                size="sm"
                                                                onClick={() =>
                                                                    changeStatus(
                                                                        party.id,
                                                                        "VOTING",
                                                                    )
                                                                }
                                                                icon="▶"
                                                            >
                                                                Lancer les Votes
                                                            </Button>
                                                        )}
                                                        {party.status ===
                                                            "VOTING" && (
                                                            <Button
                                                                variant="danger"
                                                                size="sm"
                                                                onClick={() =>
                                                                    changeStatus(
                                                                        party.id,
                                                                        "CLOSED",
                                                                    )
                                                                }
                                                                icon="🏁"
                                                            >
                                                                Clôturer
                                                            </Button>
                                                        )}
                                                    </>
                                                )}
                                            </div>

                                            {/* AJOUT : Bouton Supprimer pour Admins */}
                                            {isAdmin && (
                                                <Button
                                                    variant="ghost"
                                                    size="sm"
                                                    className="text-red-500 hover:text-red-600 hover:bg-red-50 dark:hover:bg-red-900/20"
                                                    onClick={() =>
                                                        handleDeleteParty(
                                                            party.id,
                                                            party.name,
                                                        )
                                                    }
                                                    icon={<Trash2 size={14} />}
                                                >
                                                    Supprimer
                                                </Button>
                                            )}
                                        </div>
                                    </div>

                                    <div className="party-content">
                                        {/* CAS 1: OPEN */}
                                        {party.status === "OPEN" && (
                                            <>
                                                <div className="party-actions-row">
                                                    <p className="party-subtitle">
                                                        Proposez des films !
                                                    </p>
                                                    {party.userProposalCount <
                                                    party.maxProposals ? (
                                                        <Link
                                                            href={`/search?partyId=${party.id}`}
                                                        >
                                                            <Button
                                                                size="sm"
                                                                variant="outline"
                                                                icon="➕"
                                                            >
                                                                Ajouter un film
                                                            </Button>
                                                        </Link>
                                                    ) : (
                                                        <span className="text-xs font-bold text-slate-400 uppercase border border-slate-200 rounded px-2 py-1">
                                                            Limite atteinte
                                                        </span>
                                                    )}
                                                </div>
                                                <div className="party-movies-scroll">
                                                    {party.movies.length ===
                                                    0 ? (
                                                        <div className="w-full py-8 text-center text-slate-400 italic text-sm border-2 border-dashed border-slate-200 dark:border-slate-800 rounded-xl">
                                                            La liste est vide.
                                                        </div>
                                                    ) : (
                                                        party.movies.map(
                                                            (movie) => (
                                                                <div
                                                                    key={
                                                                        movie.id
                                                                    }
                                                                    className="party-movies-item"
                                                                >
                                                                    <MovieCard
                                                                        {...movie}
                                                                        subtitle={`Par ${movie.submittedBy.name || movie.submittedBy.username}`}
                                                                        onInfo={() =>
                                                                            openDetails(
                                                                                movie,
                                                                                party.id,
                                                                            )
                                                                        }
                                                                        onClick={
                                                                            undefined
                                                                        }
                                                                        onRemove={
                                                                            user?.id ===
                                                                                movie.submittedById ||
                                                                            isAdmin
                                                                                ? () =>
                                                                                      handleRemoveMovie(
                                                                                          movie.id,
                                                                                          movie.title,
                                                                                      )
                                                                                : undefined
                                                                        }
                                                                    />
                                                                </div>
                                                            ),
                                                        )
                                                    )}
                                                </div>
                                            </>
                                        )}

                                        {/* CAS 2: VETOING */}
                                        {party.status === "VETOING" && (
                                            <>
                                                <p className="party-subtitle mb-4 text-orange-600 dark:text-orange-400 font-medium">
                                                    🚨 Phase de Veto en cours !
                                                </p>
                                                <div className="party-movies-scroll">
                                                    {party.movies.map(
                                                        (movie) => (
                                                            <div
                                                                key={movie.id}
                                                                className="party-movies-item"
                                                            >
                                                                <MovieCard
                                                                    {...movie}
                                                                    subtitle={`Par ${movie.submittedBy.name || movie.submittedBy.username}`}
                                                                    actionLabel={
                                                                        movie.isVetoed
                                                                            ? "Annuler Veto ↩️"
                                                                            : "Mettre Veto 🚫"
                                                                    }
                                                                    onAction={() =>
                                                                        handleVeto(
                                                                            movie,
                                                                            party.id,
                                                                        )
                                                                    }
                                                                    isVetoed={
                                                                        movie.isVetoed
                                                                    }
                                                                    onClick={() =>
                                                                        handleVeto(
                                                                            movie,
                                                                            party.id,
                                                                        )
                                                                    } // Clic = VETO
                                                                    onInfo={() =>
                                                                        openDetails(
                                                                            movie,
                                                                            party.id,
                                                                        )
                                                                    } // Overlay = MODALE
                                                                />
                                                            </div>
                                                        ),
                                                    )}
                                                </div>
                                            </>
                                        )}

                                        {/* CAS 3: VOTING */}
                                        {party.status === "VOTING" && (
                                            <div className="space-y-6">
                                                <VotingInterface
                                                    partyId={party.id}
                                                    movies={party.movies.filter(
                                                        (m) => !m.isVetoed,
                                                    )}
                                                    onVoteSubmitted={() =>
                                                        fetchParties()
                                                    }
                                                    onInfo={(movie) =>
                                                        openDetails(
                                                            movie,
                                                            party.id,
                                                        )
                                                    }
                                                />
                                            </div>
                                        )}

                                        {/* CAS 4: CLOSED */}
                                        {party.status === "CLOSED" && (
                                            <div className="winner-section">
                                                {party.winners &&
                                                party.winners.length > 0 ? (
                                                    <div className="space-y-4">
                                                        {party.winners.map(
                                                            (winner, idx) => (
                                                                <div
                                                                    key={idx}
                                                                    className="winner-banner"
                                                                >
                                                                    <div className="relative">
                                                                        {winner.posterPath ? (
                                                                            <img
                                                                                src={`https://image.tmdb.org/t/p/w200${winner.posterPath}`}
                                                                                className="winner-banner-poster"
                                                                                alt={
                                                                                    winner.title
                                                                                }
                                                                            />
                                                                        ) : (
                                                                            <div className="winner-banner-poster bg-slate-200 flex items-center justify-center">
                                                                                🎬
                                                                            </div>
                                                                        )}
                                                                    </div>
                                                                    <div className="winner-banner-content">
                                                                        <div className="winner-banner-label">
                                                                            Le
                                                                            grand
                                                                            gagnant
                                                                        </div>
                                                                        <h3 className="winner-banner-title">
                                                                            {
                                                                                winner.title
                                                                            }
                                                                        </h3>
                                                                        <div className="winner-banner-score">
                                                                            {
                                                                                winner.score
                                                                            }{" "}
                                                                            points
                                                                        </div>
                                                                    </div>
                                                                </div>
                                                            ),
                                                        )}
                                                    </div>
                                                ) : (
                                                    <div className="party-closed-msg">
                                                        <span className="text-3xl">
                                                            🏁
                                                        </span>
                                                        <span>
                                                            Session terminée
                                                            sans vainqueur.
                                                        </span>
                                                    </div>
                                                )}
                                            </div>
                                        )}
                                    </div>
                                </div>
                            );
                        })}
                    </div>
                )}

                {/* MODALES */}
                {detailsParty && (
                    <PartyDetailsModal
                        partyId={detailsParty.id}
                        partyName={detailsParty.name}
                        onClose={() => setDetailsParty(null)}
                    />
                )}

                {selectedMovie && (
                    <MovieDetailsModal
                        movie={selectedMovie.movie}
                        onClose={() => setSelectedMovie(null)}
                        actionLabel={
                            parties.find((p) => p.id === selectedMovie.partyId)
                                ?.status === "VETOING"
                                ? parties
                                      .find(
                                          (p) => p.id === selectedMovie.partyId,
                                      )
                                      ?.movies.find(
                                          (m) =>
                                              m.tmdbId ===
                                              Number(selectedMovie.movie.id),
                                      )?.isVetoed
                                    ? "Retirer Veto 🚫"
                                    : "Mettre un Veto 🚫"
                                : undefined
                        }
                        onAction={() => {
                            const originalMovie = parties
                                .find((p) => p.id === selectedMovie.partyId)
                                ?.movies.find(
                                    (m) =>
                                        m.tmdbId ===
                                        Number(selectedMovie.movie.id),
                                );
                            if (originalMovie) {
                                handleVeto(
                                    originalMovie,
                                    selectedMovie.partyId,
                                );
                                setSelectedMovie(null);
                            }
                        }}
                    />
                )}

                {showCreateModal && (
                    <Modal
                        isOpen={true}
                        onClose={() => setShowCreateModal(false)}
                        title="Créer une soirée"
                    >
                        <div className="space-y-6">
                            <Input
                                label="Nom"
                                value={newPartyName}
                                onChange={(e) =>
                                    setNewPartyName(e.target.value)
                                }
                                autoFocus
                            />
                            <div className="form-grid-row">
                                <div className="form-group">
                                    <label className="form-label">
                                        Films / Pers.
                                    </label>
                                    <Input
                                        type="number"
                                        min={1}
                                        max={10}
                                        value={maxProposals}
                                        onChange={(e) =>
                                            setMaxProposals(
                                                parseInt(e.target.value),
                                            )
                                        }
                                    />
                                </div>
                                <div className="form-group">
                                    <label className="form-label">
                                        Vétos / Pers.
                                    </label>
                                    <Input
                                        type="number"
                                        min={0}
                                        max={5}
                                        value={maxVetos}
                                        onChange={(e) =>
                                            setMaxVetos(
                                                parseInt(e.target.value),
                                            )
                                        }
                                    />
                                </div>
                            </div>
                            <div className="users-table-container h-48 overflow-y-auto p-2">
                                {availableUsers.map((user) => (
                                    <label
                                        key={user.id}
                                        className="settings-nav-item cursor-pointer"
                                    >
                                        <input
                                            type="checkbox"
                                            checked={selectedUsers.includes(
                                                user.id,
                                            )}
                                            onChange={(e) =>
                                                e.target.checked
                                                    ? setSelectedUsers([
                                                          ...selectedUsers,
                                                          user.id,
                                                      ])
                                                    : setSelectedUsers(
                                                          selectedUsers.filter(
                                                              (id) =>
                                                                  id !==
                                                                  user.id,
                                                          ),
                                                      )
                                            }
                                            className="rounded border-slate-300 text-blue-600 focus:ring-blue-500"
                                        />
                                        <span className="text-sm text-slate-700 dark:text-slate-300">
                                            {user.username}
                                        </span>
                                    </label>
                                ))}
                            </div>
                            <div className="flex gap-3 pt-2">
                                <Button
                                    variant="outline"
                                    className="flex-1"
                                    onClick={() => setShowCreateModal(false)}
                                >
                                    Annuler
                                </Button>
                                <Button
                                    className="flex-1"
                                    onClick={handleCreateParty}
                                >
                                    Créer
                                </Button>
                            </div>
                        </div>
                    </Modal>
                )}

                {confirmationModal && (
                    <ConfirmationModal {...confirmationModal} />
                )}
            </div>
        </div>
    );
}
