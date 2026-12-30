package server

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"socl-x/internal/auth"
	"socl-x/internal/reputation"
)

const maxExcelUploadBytes = 15 << 20 // 15 MiB

func (s *Server) SetReputation(svc *reputation.Service) {
	s.rep = svc
}

func repActor(r *http.Request) reputation.Actor {
	u, _ := auth.UserFromContext(r.Context())
	if u == nil {
		return reputation.Actor{ID: "system", Name: "system"}
	}
	name := u.DisplayName
	if name == "" {
		name = u.Username
	}
	return reputation.Actor{ID: u.ID, Name: name}
}

func (s *Server) handleGetReputationDetail(w http.ResponseWriter, r *http.Request) {
	if s.rep == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "口碑库暂不可用"})
		return
	}
	id := r.PathValue("id")
	detail, ok := s.rep.GetPublicDetail(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "未找到该口碑记录"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"detail": detail, "degraded": s.rep.Degraded()})
}

func (s *Server) handleAdminListReputation(w http.ResponseWriter, r *http.Request) {
	if s.rep == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "口碑库暂不可用"})
		return
	}
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	pageSize, _ := strconv.Atoi(q.Get("pageSize"))
	res := s.rep.AdminSearch(reputation.AdminQuery{
		Query:      q.Get("q"),
		Tier:       q.Get("tier"),
		Status:     q.Get("status"),
		Campus:     q.Get("campus"),
		Board:      q.Get("board"),
		ManualOnly: q.Get("manualOnly") == "true" || q.Get("manualOnly") == "1",
		Page:       page,
		PageSize:   pageSize,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"items":    res.Items,
		"total":    res.Total,
		"page":     res.Page,
		"pageSize": res.PageSize,
		"boards":   res.Boards,
		"campuses": res.Campuses,
		"stats":    res.Stats,
		"degraded": s.rep.Degraded(),
	})
}

func (s *Server) handleAdminGetReputation(w http.ResponseWriter, r *http.Request) {
	if s.rep == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "口碑库暂不可用"})
		return
	}
	item, ok := s.rep.AdminGet(r.PathValue("id"))
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "口碑记录不存在"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"item": item})
}

func (s *Server) handleAdminCreateReputation(w http.ResponseWriter, r *http.Request) {
	if s.rep == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "口碑库暂不可用"})
		return
	}
	var payload reputation.EntryPayload
	if err := decodeJSON(w, r, &payload); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求格式无效"})
		return
	}
	view, err := s.rep.AdminCreate(r.Context(), payload, repActor(r))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	admin, _ := auth.UserFromContext(r.Context())
	s.recordAdminAudit(r.Context(), admin, "reputation", "create_entry", view.EntryID, "密文条目", "", "新建加密口碑记录")
	writeJSON(w, http.StatusCreated, map[string]any{"item": view})
}

func (s *Server) handleAdminUpdateReputation(w http.ResponseWriter, r *http.Request) {
	if s.rep == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "口碑库暂不可用"})
		return
	}
	var body struct {
		Status  string                  `json:"status"`
		Payload reputation.EntryPayload `json:"payload"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求格式无效"})
		return
	}
	view, err := s.rep.AdminUpdate(r.Context(), r.PathValue("id"), body.Payload, body.Status, repActor(r))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	admin, _ := auth.UserFromContext(r.Context())
	s.recordAdminAudit(r.Context(), admin, "reputation", "update_entry", view.EntryID, "密文条目", "", fmt.Sprintf("status=%s, version=%d", view.Status, view.Version))
	writeJSON(w, http.StatusOK, map[string]any{"item": view})
}

func (s *Server) handleAdminDeleteReputation(w http.ResponseWriter, r *http.Request) {
	if s.rep == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "口碑库暂不可用"})
		return
	}
	if err := s.rep.AdminSetStatus(r.Context(), r.PathValue("id"), reputation.StatusDeleted, repActor(r)); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	admin, _ := auth.UserFromContext(r.Context())
	s.recordAdminAudit(r.Context(), admin, "reputation", "delete_entry", r.PathValue("id"), "密文条目", "", "软删除口碑记录")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func readUploadedBytes(w http.ResponseWriter, r *http.Request, fieldName string) ([]byte, error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxExcelUploadBytes)
	ct := r.Header.Get("Content-Type")
	if strings.HasPrefix(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(maxExcelUploadBytes); err != nil {
			return nil, err
		}
		f, _, err := r.FormFile(fieldName)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return io.ReadAll(io.LimitReader(f, maxExcelUploadBytes))
	}
	return io.ReadAll(io.LimitReader(r.Body, maxExcelUploadBytes))
}

func (s *Server) handleAdminPreviewReputationImport(w http.ResponseWriter, r *http.Request) {
	if s.rep == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "口碑库暂不可用"})
		return
	}
	raw, err := readUploadedBytes(w, r, "file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "读取上传文件失败"})
		return
	}
	preview, err := s.rep.AdminPreviewExcel(raw)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"preview": preview})
}

func (s *Server) handleAdminApplyReputationImport(w http.ResponseWriter, r *http.Request) {
	if s.rep == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "口碑库暂不可用"})
		return
	}
	var body struct {
		PreviewToken    string `json:"previewToken"`
		OverwriteManual bool   `json:"overwriteManual"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求格式无效"})
		return
	}
	res, err := s.rep.AdminApplyImport(r.Context(), body.PreviewToken, body.OverwriteManual, repActor(r))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	admin, _ := auth.UserFromContext(r.Context())
	s.recordAdminAudit(r.Context(), admin, "reputation", "import_apply", "", "Excel导入", "", fmt.Sprintf("added=%d updated=%d skipped=%d unchanged=%d", res.Added, res.Updated, res.Skipped, res.Unchanged))
	writeJSON(w, http.StatusOK, map[string]any{"result": res})
}

func (s *Server) handleAdminExportReputationBackup(w http.ResponseWriter, r *http.Request) {
	if s.rep == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "口碑库暂不可用"})
		return
	}
	raw, err := s.rep.AdminExportBackup(r.Context(), repActor(r))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "导出密文灾备失败"})
		return
	}
	admin, _ := auth.UserFromContext(r.Context())
	s.recordAdminAudit(r.Context(), admin, "reputation", "export_backup", "", "密文备份", "", fmt.Sprintf("bytes=%d", len(raw)))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="socl-reputation-backup.soclrep.enc"`)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func (s *Server) handleAdminRestoreReputationBackup(w http.ResponseWriter, r *http.Request) {
	if s.rep == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "口碑库暂不可用"})
		return
	}
	raw, err := readUploadedBytes(w, r, "file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "读取备份文件失败"})
		return
	}
	res, err := s.rep.AdminRestoreBackup(r.Context(), raw, repActor(r))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	admin, _ := auth.UserFromContext(r.Context())
	s.recordAdminAudit(r.Context(), admin, "reputation", "restore_backup", "", "密文恢复", "", fmt.Sprintf("added=%d updated=%d", res.Added, res.Updated))
	writeJSON(w, http.StatusOK, map[string]any{"result": res})
}

func (s *Server) handleAdminListReputationAliases(w http.ResponseWriter, r *http.Request) {
	if s.rep == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "口碑库暂不可用"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"aliases": s.rep.AdminListAliases()})
}

func (s *Server) handleAdminUpsertReputationAlias(w http.ResponseWriter, r *http.Request) {
	if s.rep == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "口碑库暂不可用"})
		return
	}
	var ap reputation.AliasPayload
	if err := decodeJSON(w, r, &ap); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求格式无效"})
		return
	}
	if err := s.rep.AdminUpsertAlias(r.Context(), ap, repActor(r)); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	admin, _ := auth.UserFromContext(r.Context())
	s.recordAdminAudit(r.Context(), admin, "aliases", "upsert_alias", "", ap.Kind, "", "更新别名映射")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "aliases": s.rep.AdminListAliases()})
}

func (s *Server) handleAdminDeleteReputationAlias(w http.ResponseWriter, r *http.Request) {
	if s.rep == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "口碑库暂不可用"})
		return
	}
	if err := s.rep.AdminDeleteAlias(r.Context(), r.PathValue("id"), repActor(r)); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	admin, _ := auth.UserFromContext(r.Context())
	s.recordAdminAudit(r.Context(), admin, "aliases", "delete_alias", r.PathValue("id"), "别名", "", "删除别名映射")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "aliases": s.rep.AdminListAliases()})
}

func (s *Server) handleAdminListReputationAudit(w http.ResponseWriter, r *http.Request) {
	if s.rep == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "口碑库暂不可用"})
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	logs, err := s.rep.AdminListAudit(r.Context(), limit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "读取审计日志失败"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"logs": logs})
}
