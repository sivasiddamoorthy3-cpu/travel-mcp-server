package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// TicketStatus represents the state of a ticket
type TicketStatus string

const (
	StatusBooked    TicketStatus = "booked"
	StatusCanceled  TicketStatus = "canceled"
	StatusCompleted TicketStatus = "completed"
)

// Ticket represents a travel ticket
type Ticket struct {
	ID            string       `json:"id"`
	PassengerName string       `json:"passenger_name"`
	From          string       `json:"from"`
	To            string       `json:"to"`
	DepartureTime string       `json:"departure_time"`
	ArrivalTime   string       `json:"arrival_time"`
	Price         float64      `json:"price"`
	Currency      string       `json:"currency"`
	Status        TicketStatus `json:"status"`
	BookedAt      string       `json:"booked_at"`
	CanceledAt    string       `json:"canceled_at,omitempty"`
	SeatNumber    string       `json:"seat_number"`
	TicketType    string       `json:"ticket_type"` // flight, train, bus, ferry
}

// TicketDatabase simulates a database storing tickets
var (
	ticketDB = make(map[string]*Ticket)
	dbMutex  sync.RWMutex
)

func main() {
	log.Println("🚀 Starting Travel Booking MCP Server...")

	// Create a new MCP server
	s := server.NewMCPServer(
		"Travel Booking Assistant",
		"1.0.0",
		server.WithToolCapabilities(false),
	)

	// Define and register tools
	registerBookTicketTool(s)
	registerGetTicketTool(s)
	registerCancelTicketTool(s)
	registerListTicketsTool(s)
	registerGetTicketHistoryTool(s)

	// Start the server using stdio transport (for VS Code integration)
	log.Println("✅ MCP Server initialized. Waiting for connections...")
	if err := server.ServeStdio(s); err != nil {
		log.Fatalf("❌ Server error: %v", err)
	}
}

// registerBookTicketTool defines the tool for booking tickets
func registerBookTicketTool(s *server.MCPServer) {
	tool := mcp.NewTool("book_ticket",
		mcp.WithDescription("Book a travel ticket for a passenger"),
		mcp.WithString("passenger_name",
			mcp.Required(),
			mcp.Description("Full name of the passenger"),
		),
		mcp.WithString("from",
			mcp.Required(),
			mcp.Description("Departure city or airport code (e.g., 'New York', 'JFK')"),
		),
		mcp.WithString("to",
			mcp.Required(),
			mcp.Description("Destination city or airport code (e.g., 'Los Angeles', 'LAX')"),
		),
		mcp.WithString("departure_time",
			mcp.Required(),
			mcp.Description("Departure time in format YYYY-MM-DD HH:MM"),
		),
		mcp.WithString("arrival_time",
			mcp.Required(),
			mcp.Description("Arrival time in format YYYY-MM-DD HH:MM"),
		),
		mcp.WithString("ticket_type",
			mcp.Required(),
			mcp.Description("Type of ticket: flight, train, bus, or ferry"),
		),
		mcp.WithNumber("price",
			mcp.Required(),
			mcp.Description("Price of the ticket"),
		),
		mcp.WithString("currency",
			mcp.Description("Currency code (default: USD)"),
		),
	)

	s.AddTool(tool, handleBookTicket)
}

// handleBookTicket processes ticket booking requests
func handleBookTicket(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	// Extract parameters from the request
	passengerName, _ := request.RequireString("passenger_name")
	from, _ := request.RequireString("from")
	to, _ := request.RequireString("to")
	departureTime, _ := request.RequireString("departure_time")
	arrivalTime, _ := request.RequireString("arrival_time")
	ticketType, _ := request.RequireString("ticket_type")
	price, _ := request.RequireFloat("price")
	currency := request.GetString("currency", "USD")

	// Create a new ticket
	ticket := &Ticket{
		ID:            uuid.New().String(),
		PassengerName: passengerName,
		From:          from,
		To:            to,
		DepartureTime: departureTime,
		ArrivalTime:   arrivalTime,
		Price:         price,
		Currency:      currency,
		Status:        StatusBooked,
		BookedAt:      time.Now().Format(time.RFC3339),
		SeatNumber:    generateSeatNumber(),
		TicketType:    ticketType,
	}

	// Store in database
	dbMutex.Lock()
	ticketDB[ticket.ID] = ticket
	dbMutex.Unlock()

	// Return success response
	response := map[string]interface{}{
		"status":    "success",
		"ticket_id": ticket.ID,
		"message":   fmt.Sprintf("✅ Ticket booked successfully for %s", passengerName),
		"ticket":    ticket,
	}

	data, _ := json.MarshalIndent(response, "", "  ")
	return mcp.NewToolResultText(string(data)), nil
}

// registerGetTicketTool defines the tool for retrieving ticket details
func registerGetTicketTool(s *server.MCPServer) {
	tool := mcp.NewTool("get_ticket",
		mcp.WithDescription("Retrieve details of a booked ticket by ticket ID"),
		mcp.WithString("ticket_id",
			mcp.Required(),
			mcp.Description("The unique ticket ID"),
		),
	)

	s.AddTool(tool, handleGetTicket)
}

// handleGetTicket processes ticket retrieval requests
func handleGetTicket(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	ticketID, _ := request.RequireString("ticket_id")

	// Retrieve from database
	dbMutex.RLock()
	ticket, exists := ticketDB[ticketID]
	dbMutex.RUnlock()

	if !exists {
		return mcp.NewToolResultText(fmt.Sprintf("❌ Ticket with ID '%s' not found", ticketID)), nil
	}

	response := map[string]interface{}{
		"status": "found",
		"ticket": ticket,
	}

	data, _ := json.MarshalIndent(response, "", "  ")
	return mcp.NewToolResultText(string(data)), nil
}

// registerCancelTicketTool defines the tool for canceling tickets
func registerCancelTicketTool(s *server.MCPServer) {
	tool := mcp.NewTool("cancel_ticket",
		mcp.WithDescription("Cancel a booked ticket and process a refund"),
		mcp.WithString("ticket_id",
			mcp.Required(),
			mcp.Description("The unique ticket ID to cancel"),
		),
		mcp.WithString("reason",
			mcp.Description("Reason for cancellation (optional)"),
		),
	)

	s.AddTool(tool, handleCancelTicket)
}

// handleCancelTicket processes ticket cancellation requests
func handleCancelTicket(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	ticketID, _ := request.RequireString("ticket_id")
	reason := request.GetString("reason", "User requested cancellation")

	// Update database
	dbMutex.Lock()
	ticket, exists := ticketDB[ticketID]
	dbMutex.Unlock()

	if !exists {
		return mcp.NewToolResultText(fmt.Sprintf("❌ Ticket with ID '%s' not found", ticketID)), nil
	}

	if ticket.Status == StatusCanceled {
		return mcp.NewToolResultText(fmt.Sprintf("❌ Ticket '%s' is already canceled", ticketID)), nil
	}

	// Cancel the ticket
	dbMutex.Lock()
	ticket.Status = StatusCanceled
	ticket.CanceledAt = time.Now().Format(time.RFC3339)
	dbMutex.Unlock()

	refundAmount := ticket.Price * 0.9 // 90% refund

	response := map[string]interface{}{
		"status":        "success",
		"ticket_id":     ticketID,
		"message":       fmt.Sprintf("✅ Ticket canceled successfully"),
		"reason":        reason,
		"refund_amount": refundAmount,
		"currency":      ticket.Currency,
		"canceled_at":   ticket.CanceledAt,
	}

	data, _ := json.MarshalIndent(response, "", "  ")
	return mcp.NewToolResultText(string(data)), nil
}

// registerListTicketsTool defines the tool for listing all tickets for a passenger
func registerListTicketsTool(s *server.MCPServer) {
	tool := mcp.NewTool("list_tickets",
		mcp.WithDescription("List all tickets for a specific passenger"),
		mcp.WithString("passenger_name",
			mcp.Required(),
			mcp.Description("Full name of the passenger"),
		),
	)

	s.AddTool(tool, handleListTickets)
}

// handleListTickets retrieves all tickets for a passenger
func handleListTickets(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	passengerName, _ := request.RequireString("passenger_name")

	dbMutex.RLock()
	defer dbMutex.RUnlock()

	var passengerTickets []*Ticket
	for _, ticket := range ticketDB {
		if ticket.PassengerName == passengerName {
			passengerTickets = append(passengerTickets, ticket)
		}
	}

	response := map[string]interface{}{
		"status":       "success",
		"passenger":    passengerName,
		"ticket_count": len(passengerTickets),
		"tickets":      passengerTickets,
	}

	data, _ := json.MarshalIndent(response, "", "  ")
	return mcp.NewToolResultText(string(data)), nil
}

// registerGetTicketHistoryTool defines the tool for retrieving ticket history
func registerGetTicketHistoryTool(s *server.MCPServer) {
	tool := mcp.NewTool("get_ticket_history",
		mcp.WithDescription("Get the complete history and status of a ticket"),
		mcp.WithString("ticket_id",
			mcp.Required(),
			mcp.Description("The unique ticket ID"),
		),
	)

	s.AddTool(tool, handleGetTicketHistory)
}

// handleGetTicketHistory returns full ticket history
func handleGetTicketHistory(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	ticketID, _ := request.RequireString("ticket_id")

	dbMutex.RLock()
	ticket, exists := ticketDB[ticketID]
	dbMutex.RUnlock()

	if !exists {
		return mcp.NewToolResultText(fmt.Sprintf("❌ Ticket with ID '%s' not found", ticketID)), nil
	}

	history := map[string]interface{}{
		"ticket_id":      ticket.ID,
		"passenger":      ticket.PassengerName,
		"route":          fmt.Sprintf("%s → %s", ticket.From, ticket.To),
		"ticket_type":    ticket.TicketType,
		"status":         ticket.Status,
		"booked_at":      ticket.BookedAt,
		"canceled_at":    ticket.CanceledAt,
		"departure_time": ticket.DepartureTime,
		"arrival_time":   ticket.ArrivalTime,
		"seat_number":    ticket.SeatNumber,
		"price":          fmt.Sprintf("%.2f %s", ticket.Price, ticket.Currency),
	}

	data, _ := json.MarshalIndent(history, "", "  ")
	return mcp.NewToolResultText(string(data)), nil
}

// generateSeatNumber creates a random seat number for the ticket
func generateSeatNumber() string {
	rows := []string{"A", "B", "C", "D", "E", "F"}
	row := rows[len(uuid.New().String())%len(rows)]
	seatNum := (len(uuid.New().String()) % 40) + 1
	return fmt.Sprintf("%s%d", row, seatNum)
}
