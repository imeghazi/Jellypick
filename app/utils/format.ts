export const formatDate = (dateString: string | Date | null | undefined) => {
    if (!dateString) return "-";

    const date = new Date(dateString);

    return date.toLocaleDateString("fr-FR", {
        day: "2-digit",
        month: "2-digit",
        year: "numeric"
    });
};