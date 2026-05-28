package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

var db *sql.DB

type Plan struct {
	ID         int    `json:"id"`
	BookName   string `json:"bookName"`
	TotalPages int    `json:"totalPages"`
	StartDate  string `json:"startDate"`
	EndDate    string `json:"endDate"`
}

type Participant struct {
	ID      int    `json:"id"`
	PlanID  int    `json:"planId"`
	Name    string `json:"name"`
	JoinAt  string `json:"joinAt"`
}

type Progress struct {
	ID            int    `json:"id"`
	ParticipantID int    `json:"participantId"`
	PageReached   int    `json:"pageReached"`
	ReportDate    string `json:"reportDate"`
}

type ProgressView struct {
	ParticipantID int     `json:"participantId"`
	Name          string  `json:"name"`
	CurrentPage   int     `json:"currentPage"`
	Percentage    float64 `json:"percentage"`
	IsBehind      bool    `json:"isBehind"`
}

type IdealProgress struct {
	TodayShouldBe int     `json:"todayShouldBe"`
	Percentage    float64 `json:"percentage"`
	TotalDays     int     `json:"totalDays"`
	DaysPassed    int     `json:"daysPassed"`
}

func initDB() {
	var err error
	db, err = sql.Open("sqlite3", "./reading.db")
	if err != nil {
		log.Fatal(err)
	}

	createTables := `
	CREATE TABLE IF NOT EXISTS plans (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		book_name TEXT NOT NULL,
		total_pages INTEGER NOT NULL,
		start_date TEXT NOT NULL,
		end_date TEXT NOT NULL
	);

	CREATE TABLE IF NOT EXISTS participants (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		plan_id INTEGER NOT NULL,
		name TEXT NOT NULL,
		join_at TEXT NOT NULL,
		FOREIGN KEY (plan_id) REFERENCES plans(id)
	);

	CREATE TABLE IF NOT EXISTS progress (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		participant_id INTEGER NOT NULL,
		page_reached INTEGER NOT NULL,
		report_date TEXT NOT NULL,
		FOREIGN KEY (participant_id) REFERENCES participants(id)
	);
	`
	_, err = db.Exec(createTables)
	if err != nil {
		log.Fatal(err)
	}
}

func enableCORS(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	if r.Method == "OPTIONS" {
		w.WriteHeader(http.StatusOK)
	}
}

func createPlan(w http.ResponseWriter, r *http.Request) {
	enableCORS(w, r)
	if r.Method != "POST" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var plan Plan
	err := json.NewDecoder(r.Body).Decode(&plan)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	result, err := db.Exec("INSERT INTO plans (book_name, total_pages, start_date, end_date) VALUES (?, ?, ?, ?)",
		plan.BookName, plan.TotalPages, plan.StartDate, plan.EndDate)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	id, _ := result.LastInsertId()
	plan.ID = int(id)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(plan)
}

func getPlans(w http.ResponseWriter, r *http.Request) {
	enableCORS(w, r)
	if r.Method != "GET" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	rows, err := db.Query("SELECT id, book_name, total_pages, start_date, end_date FROM plans ORDER BY id DESC")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	plans := []Plan{}
	for rows.Next() {
		var plan Plan
		err := rows.Scan(&plan.ID, &plan.BookName, &plan.TotalPages, &plan.StartDate, &plan.EndDate)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		plans = append(plans, plan)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(plans)
}

func addParticipant(w http.ResponseWriter, r *http.Request) {
	enableCORS(w, r)
	if r.Method != "POST" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var participant Participant
	err := json.NewDecoder(r.Body).Decode(&participant)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	participant.JoinAt = time.Now().Format("2006-01-02")

	result, err := db.Exec("INSERT INTO participants (plan_id, name, join_at) VALUES (?, ?, ?)",
		participant.PlanID, participant.Name, participant.JoinAt)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	id, _ := result.LastInsertId()
	participant.ID = int(id)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(participant)
}

func getParticipants(w http.ResponseWriter, r *http.Request) {
	enableCORS(w, r)
	if r.Method != "GET" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	planIDStr := r.URL.Query().Get("planId")
	planID, _ := strconv.Atoi(planIDStr)

	rows, err := db.Query("SELECT id, plan_id, name, join_at FROM participants WHERE plan_id = ? ORDER BY id", planID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	participants := []Participant{}
	for rows.Next() {
		var p Participant
		err := rows.Scan(&p.ID, &p.PlanID, &p.Name, &p.JoinAt)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		participants = append(participants, p)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(participants)
}

func reportProgress(w http.ResponseWriter, r *http.Request) {
	enableCORS(w, r)
	if r.Method != "POST" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var progress Progress
	err := json.NewDecoder(r.Body).Decode(&progress)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	var planID int
	var totalPages int
	err = db.QueryRow(`
		SELECT p.plan_id, pl.total_pages 
		FROM participants p 
		JOIN plans pl ON p.plan_id = pl.id 
		WHERE p.id = ?
	`, progress.ParticipantID).Scan(&planID, &totalPages)
	if err != nil {
		http.Error(w, "参与者不存在", http.StatusBadRequest)
		return
	}

	var lastMaxPage int
	err = db.QueryRow(`
		SELECT COALESCE(MAX(page_reached), 0) 
		FROM progress 
		WHERE participant_id = ?
	`, progress.ParticipantID).Scan(&lastMaxPage)
	if err != nil {
		lastMaxPage = 0
	}

	if progress.PageReached < lastMaxPage {
		http.Error(w, fmt.Sprintf("汇报页数不能低于上次已汇报的 %d 页", lastMaxPage), http.StatusBadRequest)
		return
	}

	if progress.PageReached > totalPages {
		http.Error(w, fmt.Sprintf("汇报页数不能超过书籍总页数 %d 页", totalPages), http.StatusBadRequest)
		return
	}

	progress.ReportDate = time.Now().Format("2006-01-02")

	var existingID int
	err = db.QueryRow("SELECT id FROM progress WHERE participant_id = ? AND report_date = ?",
		progress.ParticipantID, progress.ReportDate).Scan(&existingID)

	if err == sql.ErrNoRows {
		result, err := db.Exec("INSERT INTO progress (participant_id, page_reached, report_date) VALUES (?, ?, ?)",
			progress.ParticipantID, progress.PageReached, progress.ReportDate)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		id, _ := result.LastInsertId()
		progress.ID = int(id)
	} else if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	} else {
		_, err = db.Exec("UPDATE progress SET page_reached = ? WHERE id = ?",
			progress.PageReached, existingID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		progress.ID = existingID
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(progress)
}

func calculateIdealProgress(plan Plan) IdealProgress {
	startDate, _ := time.Parse("2006-01-02", plan.StartDate)
	endDate, _ := time.Parse("2006-01-02", plan.EndDate)
	today := time.Now()

	totalDays := int(endDate.Sub(startDate).Hours() / 24)
	if totalDays <= 0 {
		totalDays = 1
	}

	daysPassed := int(today.Sub(startDate).Hours() / 24)
	if daysPassed < 0 {
		daysPassed = 0
	}
	if daysPassed > totalDays {
		daysPassed = totalDays
	}

	pagesPerDay := float64(plan.TotalPages) / float64(totalDays)
	todayShouldBe := int(pagesPerDay * float64(daysPassed))
	percentage := float64(todayShouldBe) / float64(plan.TotalPages) * 100

	return IdealProgress{
		TodayShouldBe: todayShouldBe,
		Percentage:    percentage,
		TotalDays:     totalDays,
		DaysPassed:    daysPassed,
	}
}

func getProgressBoard(w http.ResponseWriter, r *http.Request) {
	enableCORS(w, r)
	if r.Method != "GET" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	planIDStr := r.URL.Query().Get("planId")
	planID, _ := strconv.Atoi(planIDStr)

	var plan Plan
	err := db.QueryRow("SELECT id, book_name, total_pages, start_date, end_date FROM plans WHERE id = ?", planID).
		Scan(&plan.ID, &plan.BookName, &plan.TotalPages, &plan.StartDate, &plan.EndDate)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	ideal := calculateIdealProgress(plan)

	rows, err := db.Query(`
		SELECT p.id, p.name, 
		       COALESCE((SELECT page_reached FROM progress 
		                 WHERE participant_id = p.id 
		                 ORDER BY report_date DESC, id DESC LIMIT 1), 0) as current_page
		FROM participants p
		WHERE p.plan_id = ?
	`, planID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var progressList []ProgressView
	for rows.Next() {
		var pv ProgressView
		err := rows.Scan(&pv.ParticipantID, &pv.Name, &pv.CurrentPage)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		pv.Percentage = float64(pv.CurrentPage) / float64(plan.TotalPages) * 100
		behindThreshold := float64(ideal.TodayShouldBe) * 0.9
		pv.IsBehind = float64(pv.CurrentPage) < behindThreshold
		progressList = append(progressList, pv)
	}

	sort.Slice(progressList, func(i, j int) bool {
		return progressList[i].CurrentPage > progressList[j].CurrentPage
	})

	result := map[string]interface{}{
		"plan":     plan,
		"ideal":    ideal,
		"progress": progressList,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

func getPlanDetail(w http.ResponseWriter, r *http.Request) {
	enableCORS(w, r)
	if r.Method != "GET" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	pathParts := strings.Split(r.URL.Path, "/")
	if len(pathParts) < 3 {
		http.Error(w, "Invalid path", http.StatusBadRequest)
		return
	}
	planID, _ := strconv.Atoi(pathParts[2])

	var plan Plan
	err := db.QueryRow("SELECT id, book_name, total_pages, start_date, end_date FROM plans WHERE id = ?", planID).
		Scan(&plan.ID, &plan.BookName, &plan.TotalPages, &plan.StartDate, &plan.EndDate)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(plan)
}

func main() {
	initDB()
	defer db.Close()

	http.HandleFunc("/api/plans", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			createPlan(w, r)
		} else {
			getPlans(w, r)
		}
	})

	http.HandleFunc("/api/plans/", func(w http.ResponseWriter, r *http.Request) {
		getPlanDetail(w, r)
	})

	http.HandleFunc("/api/participants", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			addParticipant(w, r)
		} else {
			getParticipants(w, r)
		}
	})

	http.HandleFunc("/api/progress", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			reportProgress(w, r)
		}
	})

	http.HandleFunc("/api/board", getProgressBoard)

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.ServeFile(w, r, "./static/index.html")
		} else {
			http.ServeFile(w, r, "./static"+r.URL.Path)
		}
	})

	fmt.Println("Server starting on :1005...")
	fmt.Println("Open http://localhost:1005 to use the app")
	log.Fatal(http.ListenAndServe(":1005", nil))
}
